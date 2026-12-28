// SPDX-License-Identifier: MIT
package presentation

import (
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"errors"
	"fmt"
	"math"
)

type ParticleWorld func(occurrence int) (lsystem.DefinitionTransform, error)

type ParticleInstance struct {
	snapshotValues                                   bool
	colorValues                                      map[int32]*particleColorValues
	sourceDataView                                   *nap.CurrentSourceView
	nativeColliderProcess                            nap.CurrentNativeParticleColliderProcess
	nativeStaged                                     bool
	nativeSelection                                  *particleNativeSelection
	nativeConstructed, nativeCopied, nativeProcessed map[int]bool
	nativeSource                                     *ParticleInstance
	currentImport                                    *nap.CurrentImport
	meshes                                           map[int32]*particleMeshCurrent
	meshUpdates                                      map[int32]*particleMeshUpdateCurrent
	meshSystems                                      map[int]*particleMeshSystemCurrent
	colliderManagers                                 map[int32]*particleColliderManagerCurrent
	colliders                                        map[int32]*particlePlanarCurrent
	modifierLinks                                    particleModifierLinks
	source                                           *EffectSource
	model                                            EffectModel
	controls                                         *nap.InlinePlayback
	systems                                          []ParticleData
	systemStates                                     []particleSystemState
	particles                                        []CityParticleView
	emitters                                         []particleEmitter
	byOccurrence                                     map[int]int
	worldInitialized                                 []byte
	paths                                            map[int]birthPath
	worlds                                           ParticleWorld
	visible                                          func(int) bool
	lightScopes                                      []nap.CurrentLightScope
	process                                          *ParticleProcess
	unemitted                                        int
	emission                                         *CityEmissionReport
	issue                                            string
}

func NewParticleInstance(source *EffectSource, model EffectModel, worlds ParticleWorld, process *ParticleProcess) (*ParticleInstance, error) {
	return newParticleInstanceControls(source, model, worlds, process, true, func(*nap.InlineRig) (*nap.InlinePlayback, error) { return nil, nil })
}

func newParticleInstanceControls(source *EffectSource, model EffectModel, worlds ParticleWorld, process *ParticleProcess, constructColliders bool, instance func(*nap.InlineRig) (*nap.InlinePlayback, error)) (*ParticleInstance, error) {
	if source == nil {
		return nil, errors.New("missing particle source")
	}
	if source.Issue != "" {
		return nil, errors.New(source.Issue)
	}
	if worlds == nil {
		return nil, errors.New("missing particle CURRENT world owner")
	}
	e := &ParticleInstance{model: model, worlds: worlds, process: process}
	e.prepareControls(source, instance)
	e.lightScopes = make([]nap.CurrentLightScope, len(e.systems))
	if e.issue != "" {
		return nil, errors.New(e.issue)
	}
	if constructColliders {
		if err := e.constructCurrentColliders(); err != nil {
			return nil, err
		}
	}
	return e, nil
}
func (e *ParticleInstance) World(occurrence int) (lsystem.DefinitionTransform, error) {
	if e.worlds == nil {
		return lsystem.DefinitionTransform{}, errors.New("particle CURRENT has no world owner")
	}
	world, err := e.worlds(occurrence)
	if err == nil {
		err = lsystem.ValidateInstanceTransform(world)
	}
	return world, err
}
func (e *ParticleInstance) BindCurrentVisibility(visible func(int) bool) { e.visible = visible }
func (e *ParticleInstance) BindParticleProcess(process *ParticleProcess) { e.process = process }
func (e *ParticleInstance) CurrentControls() *nap.InlinePlayback         { return e.controls }
func (e *ParticleInstance) SetCurrentLightScope(occurrence int, scope nap.CurrentLightScope) error {
	index, ok := e.byOccurrence[occurrence]
	if !ok {
		return fmt.Errorf("missing CURRENT effect occurrence %d", occurrence)
	}
	e.lightScopes[index] = scope
	return nil
}
func (e *ParticleInstance) Particles() []*CityParticleView {
	result := make([]*CityParticleView, 0, len(e.particles))
	for i := range e.particles {
		if !e.systems[i].retired {
			result = append(result, &e.particles[i])
		}
	}
	return result
}
func (e *ParticleInstance) LocalBound(occurrence int) (nap.NIFBoundingSphere, error) {
	i, ok := e.byOccurrence[occurrence]
	if !ok {
		return nap.NIFBoundingSphere{}, fmt.Errorf("missing particle occurrence %d", occurrence)
	}
	return e.systems[i].Bound, nil
}
func (e *ParticleInstance) indexPaths(path birthPath) {
	for i, node := range path {
		e.paths[node.occurrence] = path[:i+1]
	}
}

func (e *ParticleInstance) staticWorld(occurrence int, origin [3]float32, scale float32, attached bool) (lsystem.DefinitionTransform, error) {
	path := e.paths[occurrence]
	if len(path) == 0 || path[len(path)-1] == nil || path[len(path)-1].record == nil {
		return lsystem.DefinitionTransform{}, fmt.Errorf("missing static particle path %d", occurrence)
	}
	if e.source == nil || e.source.Walk == nil {
		return lsystem.DefinitionTransform{}, errors.New("missing static particle source")
	}

	validated, err := staticBirthPath(path[len(path)-1], e.source.Walk)
	if err != nil {
		return lsystem.DefinitionTransform{}, err
	}
	return validated.current(origin, scale, attached)
}

type particleEmitter struct {
	issue                error
	velocities           []nap.NIFVec3
	gravityDraws         uint64
	parent               *ParticleInstance
	data                 *ParticleData
	template             *ParticleTemplate
	working              volumeBirth
	system               *particleSystemState
	bounds               map[int]*particleBoundary
	batches, born, draws uint64
	last                 CityBirthReport
	occurrence           int
	playback             *nap.EmissionPlayback
}

func (e *ParticleInstance) prepare(s *EffectSource) {
	e.prepareControls(s, nil)
}

func (e *ParticleInstance) prepareControls(s *EffectSource, instance func(*nap.InlineRig) (*nap.InlinePlayback, error)) {
	e.source = s
	if s.Walk != nil {
		e.modifierLinks = newParticleModifierLinks(s.Walk.Records)
	}
	e.byOccurrence = make(map[int]int, len(s.Systems))
	e.meshSystems = make(map[int]*particleMeshSystemCurrent)
	e.meshUpdates = make(map[int32]*particleMeshUpdateCurrent)
	e.paths = make(map[int]birthPath)
	var controlsErr error
	if instance != nil {

		e.controls, controlsErr = instance(s.inline)
	} else {
		var records []nap.NIFRecordRange
		if s.Walk != nil {
			records = s.Walk.Records
		}
		e.controls, controlsErr = s.inline.InstanceCurrentParticleControls(records)
	}
	if controlsErr != nil {
		e.issue = controlsErr.Error()
		return
	}
	systems := make([]ParticleData, len(s.Systems))
	meshDataOwners := make(map[uint32]bool)
	for i, system := range s.Systems {
		if system.Data != nil && system.Data.Mesh != nil {
			if meshDataOwners[system.DataRecord] {
				e.issue = "shared SOURCE MeshData requires its one physical Data owner"
				return
			}
			meshDataOwners[system.DataRecord] = true
		}
		data, err := newParticleData(system.Data, e.process)
		if err != nil {
			e.issue = err.Error()
			return
		}
		systems[i] = data
	}
	e.systems = systems
	e.systemStates = make([]particleSystemState, len(systems))
	for i := range e.systemStates {
		e.systemStates[i] = newParticleSystemState()
		if !s.Systems[i].WorldSpace {
			e.systemStates[i].worldSpace = 0
		}
	}
	e.worldInitialized = make([]byte, len(systems))
	e.particles = make([]CityParticleView, len(systems))
	for i := range systems {
		e.byOccurrence[s.Systems[i].Occurrence] = i
		if s.Walk != nil && s.Systems[i].System < uint32(len(s.Walk.Records)) && s.Walk.Records[s.Systems[i].System].Type == "NiMeshParticleSystem" {
			e.meshSystems[s.Systems[i].Occurrence] = &particleMeshSystemCurrent{update: 1}
		}
		e.indexPaths(s.Systems[i].worldPath)
		for _, plan := range s.Systems[i].births {
			e.indexPaths(plan.frame.system)
			e.indexPaths(plan.frame.emitter)
		}
		for _, mod := range s.Systems[i].updates {
			e.indexPaths(mod.frame.system)
			e.indexPaths(mod.frame.emitter)
		}
		e.particles[i] = CityParticleView{parent: e, Current: &systems[i], Template: &s.Systems[i]}
	}
	for i := range s.Systems {
		sys := &s.Systems[i]
		if sys.Emission != nil || sys.EmissionIssue != "" {
			if e.emission == nil {
				e.emission = &CityEmissionReport{}
			}
			if sys.EmissionIssue != "" {
				e.emission.Issues = append(e.emission.Issues, sys.EmissionIssue)
				continue
			}
			playback, err := sys.Emission.InstanceWithSystemTime(&e.systemStates[i].previous, e.controls)
			if err != nil {
				e.issue = err.Error()
				return
			}
			e.emission.Sources++
			e.unemitted++
			e.emitters = append(e.emitters, particleEmitter{occurrence: sys.Occurrence, playback: playback, parent: e, data: &systems[i], template: sys, system: &e.systemStates[i]})
		}
	}
}

func (e *ParticleInstance) sample(at float32, cache *nap.InlineTimeCache) (bool, error) {
	channel := 0
	changed := false
	for i := range e.emitters {
		slot := &e.emitters[i]
		if slot.playback.Blocked() {
			continue
		}
		if e.controls != nil {
			var err error
			channel, err = e.controls.SampleThrough(at, cache, channel, slot.occurrence)
			if err != nil {
				return changed, err
			}
		}
		updated, err := e.advanceEmitter(slot, at, cache)
		changed = changed || updated
		if err != nil {
			return changed, err
		}
	}
	if e.controls != nil {
		_, err := e.controls.SampleThrough(at, cache, channel, math.MaxInt)
		return changed, err
	}
	return changed, nil
}

func (e *ParticleInstance) AdvanceSystem(occurrence int, at float32, cache *nap.InlineTimeCache) error {
	index, ok := e.byOccurrence[occurrence]
	if !ok {
		return fmt.Errorf("missing particle occurrence %d", occurrence)
	}
	source := e.particles[index].Template
	if source.EmissionIssue != "" {
		return errors.New(source.EmissionIssue)
	}
	for i := range e.emitters {
		slot := &e.emitters[i]
		if slot.occurrence != occurrence {
			continue
		}
		if _, err := e.advanceEmitter(slot, at, cache); err != nil {
			return err
		}
		if slot.issue != nil {
			return slot.issue
		}
		if slot.playback.Pending() != nil {
			return fmt.Errorf("particle occurrence %d has a pending birth without process CRT", occurrence)
		}
		return nil
	}
	if source.Emission != nil {
		return fmt.Errorf("missing controller owner for particle occurrence %d", occurrence)
	}
	return nil
}

func (e *ParticleInstance) SampleCurrentController(id int32, owner, occurrence int, at float32, cache *nap.InlineTimeCache) (bool, error) {
	index, ok := e.byOccurrence[occurrence]
	if !ok {
		return false, nil
	}
	source := e.particles[index].Template
	if int(source.System) != owner {
		return false, nil
	}
	if !source.Emission.HandlesController(id) {

		if source.EmissionIssue != "" && e.source.Walk != nil && id >= 0 && int(id) < len(e.source.Walk.Records) {
			switch e.source.Walk.Records[id].Type {
			case "NiPSysEmitterCtlr", "NiPSysEmitterDeclinationCtlr", "NiPSysEmitterDeclinationVarCtlr", "NiPSysEmitterInitialRadiusCtlr", "NiPSysEmitterPlanarAngleCtlr", "NiPSysEmitterPlanarAngleVarCtlr", "NiPSysEmitterSpeedCtlr", "NiPSysEmitterLifeSpanCtlr", "NiPSysResetOnLoopCtlr", "NiPSysUpdateCtlr":
				return true, errors.New(source.EmissionIssue)
			}
		}
		return false, nil
	}
	for i := range e.emitters {
		slot := &e.emitters[i]
		if slot.occurrence != occurrence {
			continue
		}
		if err := slot.playback.ControllerAdmissionIssue(id); err != nil {
			return true, err
		}
		_, err := e.advanceEmitterCall(slot, func(actions *nap.EmissionActions) error {
			_, err := slot.playback.AdvanceControllerLive(id, at, cache, actions)
			return err
		})
		if err != nil {
			return true, err
		}
		if slot.issue != nil {
			return true, slot.issue
		}
		if slot.playback.Pending() != nil {
			return true, fmt.Errorf("particle occurrence %d has a pending birth without process CRT", occurrence)
		}
		return true, nil
	}
	return true, fmt.Errorf("missing controller owner for particle occurrence %d", occurrence)
}

func (e *ParticleInstance) AfterCurrentProperty(_ int) error {
	if e.controls == nil {
		return nil
	}
	for i := range e.particles {
		if e.systems[i].retired {
			continue
		}
		if err := e.particles[i].MaterialIssue(); err != nil {
			return err
		}
	}
	return nil
}

func (e *ParticleInstance) SampleOwner(owner int, at float32, cache *nap.InlineTimeCache) error {
	if err := e.validateOwner(owner); err != nil {
		return err
	}
	if e.controls == nil {
		return nil
	}
	if err := e.controls.SampleOwner(owner, at, cache); err != nil {
		return err
	}
	return e.AfterCurrentProperty(owner)
}

func (e *ParticleInstance) validateOwner(owner int) error {
	if e.source.Walk == nil || owner < 0 || owner >= len(e.source.Walk.Records) {
		return errors.New("particle controller owner outside source")
	}
	records := e.source.Walk.Records
	next := func(record int, role string) int32 {
		for _, r := range records[record].References {
			if r.Role == role {
				return r.Value
			}
		}
		return -1
	}
	visited := 0
	for id := next(owner, "controller"); id >= 0; id = next(int(id), "next") {
		if int(id) >= len(records) || visited >= len(records) {
			return errors.New("invalid CURRENT controller chain")
		}
		visited++
		known := e.controls.HandlesController(id)

		if !known && e.nativeSelection == nil {
			for _, system := range e.source.Systems {
				if system.Emission.HandlesController(id) {
					known = true
					break
				}
			}
		}
		if !known {
			return fmt.Errorf("CURRENT %s %d has no controller owner", records[id].Type, id)
		}
	}
	return nil
}

func (e *ParticleInstance) advanceEmitter(slot *particleEmitter, at float32, cache *nap.InlineTimeCache) (bool, error) {
	if err := slot.template.Emission.WholePlanIssue(); err != nil {
		return false, err
	}
	return e.advanceEmitterCall(slot, func(actions *nap.EmissionActions) error {
		return slot.playback.AdvanceLive(at, cache, actions)
	})
}

func (e *ParticleInstance) advanceEmitterCall(slot *particleEmitter, advance func(*nap.EmissionActions) error) (bool, error) {
	v := slot.playback
	if v.Blocked() {
		return false, slot.issue
	}
	oldBatches, oldBorn, oldDraws := slot.batches, slot.born, slot.draws
	oldActive, oldAdded := slot.data.Active, slot.data.Added

	actions := nap.EmissionActions{Update: slot.update}
	birth := slot.birth
	if e.modifierLinks.started || e.currentImport != nil {
		birth = slot.birthCurrent
	}
	if e.snapshotValues {
		actions.Update, birth = slot.plotStandaloneUpdate, slot.plotBirth
	}
	actions.Birth = func(d *nap.EmissionDemand) (bool, error) {
		if len(d.Offsets) > 0 && e.process.Random() == nil {
			return false, nil
		}
		return birth(d)
	}
	err := advance(&actions)
	if err != nil {
		slot.issue = err
		if random := e.process.Random(); random != nil {
			var prefix *particleSpawnPrefixError
			var birthPrefix *particleBoundBirthPrefixError
			knownSpawn := errors.As(err, &prefix) && prefix != nil && prefix.random == random
			retainedBirth := errors.As(err, &birthPrefix) && birthPrefix != nil && birthPrefix.random == random
			if !knownSpawn && !retainedBirth {
				random.Lose()
			}
		}
	}
	batch := v.Pending()
	if err == nil && batch == nil && oldBatches == slot.batches && oldActive == slot.data.Active && oldAdded == slot.data.Added {
		return false, nil
	}
	previous := e.emission
	next := &CityEmissionReport{Sources: previous.Sources, Batches: previous.Batches, Born: previous.Born, Draws: previous.Draws, Last: previous.Last}
	next.Pending = append(next.Pending, previous.Pending...)
	next.Issues = append(next.Issues, previous.Issues...)
	if slot.batches != oldBatches {
		next.Batches += slot.batches - oldBatches
		next.Born += slot.born - oldBorn
		next.Draws += slot.draws - oldDraws
		last := slot.last
		next.Last = &last
	}
	if err != nil {
		next.Issues = append(next.Issues, err.Error())
	}
	if batch != nil {
		next.Pending = append(next.Pending, batch)
	}
	if v.Blocked() {
		e.unemitted--
	}
	for i := range e.emitters {
		next.GravityDraws += e.emitters[i].gravityDraws
	}
	e.emission = next
	return true, err
}

func (s *particleEmitter) birth(d *nap.EmissionDemand) (bool, error) {
	return s.birthWithTarget(d, s.data, s.template.births[d.Modifier])
}

func (s *particleEmitter) birthWithTarget(d *nap.EmissionDemand, data *ParticleData, plan *birthPlan) (bool, error) {
	if plan == nil {
		return false, fmt.Errorf("missing reached emitter %d", d.Modifier)
	}

	if data == nil {
		return false, errors.New("emitter has no CURRENT particle Data")
	}
	if len(d.Offsets) == 0 {
		return true, nil
	}
	if plan.issue != "" {
		return false, errors.New(plan.issue)
	}
	var world lsystem.DefinitionTransform
	var volume nap.NIFVolumeEmitter
	var mesh nap.NIFMeshEmitter
	var meshState *particleMeshCurrent
	var common *nap.NIFEmitterParameters
	var err error
	if plan.mesh != nil {
		meshState = s.parent.meshes[d.Modifier]
		if meshState == nil || !meshState.linked || s.parent.currentImport == nil {
			return false, errors.New("Mesh birth has not reached its physical CURRENT Link")
		}
		mesh = *plan.mesh
		mesh.VelocityMode, mesh.EmissionMode = meshState.slots.velocityMode, meshState.slots.emissionMode
		mesh.Direction = nap.NIFVec3{X: meshState.slots.direction[0], Y: meshState.slots.direction[1], Z: meshState.slots.direction[2]}
		common = &mesh.NIFEmitterParameters
	} else {
		world, err = s.current(&plan.frame)
		if err != nil {
			return false, err
		}
		if plan.volume.Object < 0 {
			globals, ok := s.parent.process.Globals()
			if !ok {
				return false, errors.New("null emitter has no process constructor origin")
			}
			world.Translation = globals.ConstructorOrigin
		}
		volume = *plan.volume
		common = &volume.NIFEmitterParameters
	}

	if s.parent.modifierLinks.inputs != nil {
		input, err := s.parent.currentEmitterFloatInput(d.Modifier)
		if err != nil {
			return false, err
		}
		input.storeEmitter(common)
	}

	if d.DeclinationVariation != nil {
		common.DeclinationVariation = *d.DeclinationVariation
	}
	b := &s.working
	b.rotations, b.kind, b.process = plan.rotations, plan.kind, s.parent.process
	for {
		cursor, valid := s.parent.process.Random().Begin()
		if !valid {
			return false, nil
		}
		before := cursor.Current()
		if meshState != nil {
			err = b.prepareMesh(data, &mesh, d.SystemTime, d.Offsets, world, &cursor, meshState.slots.meshes.count, func(slot uint16) (*meshBirthGeometry, error) {
				return s.parent.meshGeometry(meshState, slot)
			})
		} else {
			err = b.prepare(data, &volume, d.SystemTime, d.Offsets, world, &cursor)
		}
		if err != nil {
			return false, err
		}
		after := cursor.Current()
		if !cursor.Commit() {
			continue
		}
		b.applyEmitter(data, common)
		s.last = CityBirthReport{System: d.System, Modifier: d.Modifier, SystemTime: d.SystemTime, Before: before, After: after, Slots: len(b.slots), Draws: b.draws}
		if len(b.slots) > 0 {
			s.last.FirstPosition = b.slots[0].position
		}
		s.batches++
		s.draws += uint64(b.draws)
		s.born += uint64(len(b.slots))
		return true, nil
	}
}

func (s *particleEmitter) current(pair *particleWorldPair) (lsystem.DefinitionTransform, error) {
	if len(pair.emitter) == 0 {
		return lsystem.DefinitionTransform{Rotation: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1}, nil
	}
	system, err := s.parent.World(pair.system[len(pair.system)-1].occurrence)
	if err != nil {
		return system, err
	}
	inverse, err := lsystem.InverseInstanceTransform(system, lsystem.DefinitionPrecision24)
	if err != nil {
		return inverse, err
	}
	emitter, err := s.parent.World(pair.emitter[len(pair.emitter)-1].occurrence)
	if err != nil {
		return emitter, err
	}
	return lsystem.ComposeInstanceTransform(inverse, emitter, lsystem.DefinitionPrecision24)
}

func (e *ParticleInstance) SampleNode(record int, current nap.PoseNode, at float32, cache *nap.InlineTimeCache) (nap.PoseNode, error) {
	if err := e.validateOwner(record); err != nil {
		return current, err
	}
	if e.controls == nil {
		return current, nil
	}
	return e.controls.SampleNode(record, current, at, cache)
}
