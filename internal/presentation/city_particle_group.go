package presentation

import (
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"fmt"
	"slices"
)

type CityRigid struct {
	Model    EffectModel
	Playback *nap.InlinePlayback
}

type CityEmissionReport struct {
	Sources                            int
	Batches, Born, Draws, GravityDraws uint64                `json:",omitempty"`
	Last                               *CityBirthReport      `json:",omitempty"`
	Pending                            []*nap.EmissionDemand `json:",omitempty"`
	Issues                             []string              `json:",omitempty"`
}
type ParticleBufferReport struct {
	Emission                *CityEmissionReport `json:",omitempty"`
	RigidIssue              string              `json:",omitempty"`
	Effect                  string
	CreatedAt               float32
	Systems                 int
	Capacity, Active, Added uint64
	Waiting, Stopped        bool
	Issue                   string `json:",omitempty"`
}
type CityBirthReport struct {
	System, Modifier int32
	SystemTime       float32
	Before, After    uint32
	Slots, Draws     int
	FirstPosition    nap.NIFVec3
}
type cityParticleInstance struct {
	cacheName      string
	currentRoot    nap.CurrentAVReference
	currentSystems []nap.CurrentAVReference
	stopped, seen  bool
	next, previous *cityParticleInstance
	*ParticleInstance
	frame            *birthFrame
	attached, enable bool
	rigid            CityRigid
	rigidIssue       string
	createdAt        float32
	waiting, wanted  bool
}

type CityParticleGroup struct {
	currentCall                        *cityParticleCurrentCall
	listRetired                        bool
	frame                              birthFrame
	initialized, waiting, draining     bool
	revision                           uint64
	byName                             map[string]*cityParticleInstance
	head                               *cityParticleInstance
	count                              uint32
	report                             []ParticleBufferReport
	particles                          []*CityParticleView
	attached                           []*CityRigid
	slots                              []*cityParticleInstance
	geometryRevision, particleRevision uint64
	emissionChanged                    bool
}

func (g *CityParticleGroup) BindParticleFrame(origin [3]float32, process *ParticleProcess) {
	g.frame = birthFrame{origin: origin, process: process}
	for entry := g.first(); entry != nil; entry = g.next(entry) {
		entry.process = process
	}
}

func (g *CityParticleGroup) Sync(d CityEffects, entityTime float32, cache *nap.InlineTimeCache) []ParticleBufferReport {
	if g.listRetired {
		return []ParticleBufferReport{{Issue: "City effects requested after physical cache terminal"}}
	}
	g.constructList()
	if g.initialized && g.revision == d.Revision && !g.emissionChanged && !g.changed() {
		return g.report
	}
	if !g.initialized || g.revision != d.Revision {
		for entry := g.first(); entry != nil; entry = g.next(entry) {
			entry.wanted = false
		}
		for _, m := range d.Models {
			entry := g.byName[m.Type]
			if entry == nil {
				if g.byName == nil {
					g.byName = make(map[string]*cityParticleInstance)
				}
				entry = &cityParticleInstance{cacheName: m.Type, frame: &g.frame, ParticleInstance: &ParticleInstance{model: m, issue: m.Issue}, waiting: m.Asset != nil}
				g.byName[m.Type] = entry
				g.appendEntry(entry)
			}
			entry.wanted = true
		}
		for entry := g.first(); entry != nil; entry = g.next(entry) {
			if entry.attached && entry.enable != entry.wanted {
				entry.enable = entry.wanted
				for i := range entry.emitters {
					entry.emitters[i].playback.SetFirstEmitterActive(entry.wanted)
				}
			}
		}
		g.revision = d.Revision
		g.initialized = true
	}
	g.waiting = false
	g.draining = false
	var report []ParticleBufferReport
	var removed bool
	for entry := g.first(); entry != nil; {
		next := g.next(entry)
		if entry.wanted && entry.waiting {
			if src := entry.model.Asset.Source(); src != nil {
				entry.waiting = false
				entry.issue = src.Issue
				if entry.issue == "" {
					entry.ParticleInstance.prepare(src)
					entry.process = g.frame.process
					entry.worlds = entry.cityWorld
					if entry.issue == "" {
						if err := entry.bindDirectCurrent(cache); err != nil {
							entry.issue = err.Error()
						}
					}
					if entry.issue == "" {
						entry.createdAt = entityTime
						entry.rigidIssue = src.RigidIssue
						if src.inline != nil {
							if len(entry.controls.Pose.Shapes) != 0 {
								entry.rigid = CityRigid{Model: entry.model, Playback: entry.controls}
							}
						}
						if _, err := entry.sample(0, cache); err != nil {
							entry.rigidIssue = err.Error()
						}
						g.attach(entry)
						entry.attached, entry.enable = true, true
						g.updateAfterChange(entityTime, cache)
						for i := range entry.emitters {
							entry.emitters[i].playback.SetFirstEmitterActive(true)
						}
					}
				}
			} else {
				g.waiting = true
			}
		}
		row := ParticleBufferReport{RigidIssue: entry.rigidIssue, Effect: entry.model.Type, CreatedAt: entry.createdAt, Systems: len(entry.systems), Waiting: entry.waiting, Stopped: !entry.wanted, Issue: entry.issue}
		for i := range entry.systems {
			data := &entry.systems[i]
			row.Capacity += uint64(data.Source.Geometry.VertexCount)
			row.Active += uint64(data.Active)
			row.Added += uint64(data.Added)
		}

		if !entry.wanted && row.Active == 0 {
			delete(g.byName, entry.model.Type)
			for i, member := range g.slots {
				if member == entry {
					g.slots[i] = nil
					removed = true
					break
				}
			}
			g.eraseEntry(entry)
			entry = next
			continue
		}
		if !entry.wanted {
			g.draining = true
		}
		report = append(report, row)
		entry = next
	}
	g.report = report
	if removed {
		g.geometryRevision++
		g.updateAfterChange(entityTime, cache)
	}
	if g.particleRevision != g.geometryRevision {
		clear(g.particles)
		g.particles = g.particles[:0]
		for _, entry := range g.slots {
			if entry != nil {
				for i := range entry.particles {
					g.particles = append(g.particles, &entry.particles[i])
				}
			}
		}
		g.particleRevision = g.geometryRevision
	}
	clear(g.attached)
	g.attached = g.attached[:0]
	for _, entry := range g.slots {
		if entry == nil {
			continue
		}
		if entry.rigid.Playback != nil && entry.rigidIssue == "" {
			g.attached = append(g.attached, &entry.rigid)
		}
	}
	for e, i := g.first(), 0; e != nil; e, i = g.next(e), i+1 {
		report[i].RigidIssue = e.rigidIssue
		report[i].Emission = e.emission
	}
	g.emissionChanged = false
	return report
}

func (g *CityParticleGroup) changed() bool {
	if !g.waiting && !g.draining {
		return false
	}
	for entry, i := g.first(), 0; entry != nil; entry, i = g.next(entry), i+1 {
		if entry.wanted {
			if entry.waiting && entry.model.Asset.Source() != nil {
				return true
			}
			continue
		}
		var active, added uint64
		for j := range entry.systems {
			active += uint64(entry.systems[j].Active)
			added += uint64(entry.systems[j].Added)
		}
		if active != g.report[i].Active || added != g.report[i].Added {
			return true
		}
	}
	return false
}

func (g *CityParticleGroup) attach(e *cityParticleInstance) {
	g.geometryRevision++
	for i, member := range g.slots {
		if member == nil {
			g.slots[i] = e
			return
		}
	}
	g.slots = append(g.slots, e)
}
func (g *CityParticleGroup) updateAfterChange(at float32, cache *nap.InlineTimeCache) {
	for _, entry := range g.slots {
		if entry == nil {
			continue
		}
		changed, err := entry.sample(at, cache)
		g.emissionChanged = g.emissionChanged || changed
		if err != nil {
			entry.rigidIssue = err.Error()
		}
	}
}

func (g *CityParticleGroup) DrawSlot(name string) int {
	if e := g.byName[name]; e != nil {
		return slices.Index(g.slots, e)
	}
	return -1
}

func (g *CityParticleGroup) GeometryRevision() uint64 { return g.geometryRevision }
func (g *CityParticleGroup) Rigids() []*CityRigid     { return g.attached }
func (g *CityParticleGroup) Sample(at float32, cache *nap.InlineTimeCache) error {
	for _, e := range g.slots {
		if e == nil {
			continue
		}
		changed, err := e.sample(at, cache)
		g.emissionChanged = g.emissionChanged || changed
		if err != nil {
			return fmt.Errorf("City effect %s (%s): %w", e.model.Type, e.model.Path, err)
		}
	}
	return nil
}

func (e *cityParticleInstance) bindDirectCurrent(clock *nap.InlineTimeCache) error {
	if len(e.emitters) == 0 {
		return nil
	}
	if e.currentImport != nil {
		return BindCurrentParticleImport(e.currentImport)
	}
	effect, err := PrepareCurrentEffect(e.source)
	if err != nil {
		return err
	}
	tree := nap.NewCurrentTree(clock)
	origin, err := tree.Import(effect.Rig, func(nap.CurrentWorld) (nap.CurrentRuntime, error) {
		return e.ParticleInstance, nil
	})
	if err != nil {
		return err
	}
	return BindCurrentParticleImport(origin)
}

func (e *cityParticleInstance) cityWorld(occurrence int) (lsystem.DefinitionTransform, error) {
	return e.staticWorld(occurrence, e.frame.origin, e.model.Scale, e.attached)
}
