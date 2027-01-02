// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

type SourceInventory struct {
	Version         string
	Records         map[string]int
	Named           []SourceRecordLabel `json:",omitempty"`
	UnboundGeometry []SourceRecordLabel `json:",omitempty"`
}

type SourceRecordLabel struct {
	Record                uint32
	Type                  string
	Name, Shader, Texture string  `json:",omitempty"`
	Capacity, Active      *uint16 `json:",omitempty"`
}

func (i *CurrentImport) SourceInventory() (SourceInventory, error) {
	if i == nil || i.rig == nil || i.rig.geometry == nil {
		return SourceInventory{}, errors.New("source inventory requires an imported model")
	}
	walk := i.rig.geometry.Walk
	out := SourceInventory{Version: walk.Version, Records: make(map[string]int)}
	for _, r := range walk.Records {
		out.Records[r.Type]++
		if unboundGeometryData(&r) {
			out.UnboundGeometry = append(out.UnboundGeometry, SourceRecordLabel{Record: r.Index, Type: r.Type, Name: r.Name})
		}
		if !r.ShaderPresent && r.Shader == "" && r.ExternalTexture == "" && r.Type != "NiMaterialProperty" && r.Type != "NiSourceTexture" && r.Modifier == nil && r.ParticleData == nil && r.Type != "NiParticleSystem" && r.Type != "NiMeshParticleSystem" {
			continue
		}
		x := SourceRecordLabel{Record: r.Index, Type: r.Type, Name: r.Name, Shader: r.Shader, Texture: r.ExternalTexture}
		if d := r.ParticleData; d != nil {
			capacity, active := d.Geometry.VertexCount, d.Active
			x.Capacity, x.Active = &capacity, &active
		}
		out.Named = append(out.Named, x)
	}
	return out, nil
}

type CurrentImportObservation struct {
	Uninstantiated []int `json:",omitempty"`
	Retired        []int `json:",omitempty"`
	Replaced       []int `json:",omitempty"`
	Objects        int
	Controllers    map[string]int               `json:",omitempty"`
	Systems        []CurrentSystemSample        `json:",omitempty"`
	Materials      []CurrentMaterialSample      `json:",omitempty"`
	Shaders        []CurrentTechniqueSample     `json:",omitempty"`
	Skins          []CurrentSkinSample          `json:",omitempty"`
	TextureEffects []CurrentTextureEffectSample `json:",omitempty"`
}

type CurrentTextureEffectSample struct {
	Object, Record                  int
	Type, Generation, Filter, Clamp uint32
	Enabled, Clip, Derived          bool
	Texture                         int32
	SourceObserved, SourceBound     bool
}

type CurrentSkinSample struct {
	Object, SourceLinks, InstanceLinks, DataBones int
	Partition, VertexWeights                      bool
}

type CurrentSystemSample struct {
	Object, Record int
	Type           string
	Active         uint16
	WorldBoundBits [4]uint32
	Emitters       []CurrentEmitterSample `json:",omitempty"`
	Emission       *CurrentEmissionSample `json:",omitempty"`
}

type CurrentEmissionSample struct {
	Capacity, Added            uint16
	Batches, Born, RandomDraws uint64
}

type currentEmissionObserver interface {
	ObserveCurrentEmission(*CurrentImport, int, CurrentParticleDataReference) (CurrentEmissionSample, error)
}

type CurrentEmitterSample struct {
	Record                                    int
	Name                                      string
	Flags                                     uint16
	Active                                    byte
	RateInput, ActiveInput, Resolved, Sampled bool
	CacheKnown, RateSelected                  bool
	ScaledBits, PreviousBits                  uint32
	Rate                                      *CurrentEmitterRateSample `json:",omitempty"`
}

type CurrentEmitterRateSample struct {
	Record              int32
	ValueBits, LastBits uint32
}

func (c *currentTimeController) observeEmitter() CurrentEmitterSample {
	p := c.particle
	out := CurrentEmitterSample{Record: c.record, Name: c.named.name, Flags: c.clock.Flags, Active: p.active,
		RateInput: c.scalar != nil || c.singleBlend != nil, ActiveInput: c.visibility != nil || c.visibilityBlend != nil,
		Resolved: c.named.cached != nil, CacheKnown: p.selectedKnown,
		ScaledBits: math.Float32bits(p.clock.scaled), PreviousBits: math.Float32bits(p.previous)}
	id := p.selectedFloat
	if !p.selectedKnown || id == (currentKFInputIdentity{}) {
		return out
	}
	out.RateSelected = true
	var rate *currentFloatState
	if id.current != nil {
		rate = id.current.floats[id.record]
	} else if id.scalar != nil && !id.scalar.life.terminal {
		rate = id.scalar.floating
	}
	if rate != nil {
		out.Rate = &CurrentEmitterRateSample{Record: id.record, ValueBits: math.Float32bits(rate.value), LastBits: math.Float32bits(rate.last)}
		out.Sampled = rate.last != currentBlendUnset
	}
	return out
}

type CurrentMaterialSample struct {
	Object            int
	Record            int32
	Revision          uint32
	Diffuse, Emissive [3]uint32
	Alpha, Glossiness uint32
}
type CurrentTechniqueSample struct {
	Object            int
	Effect, Technique string
	Implementation    uint32
	Initialized       bool
}

func (i *CurrentImport) ObserveCurrent() (CurrentImportObservation, error) {
	var out CurrentImportObservation
	if i == nil || i.tree == nil || !i.tree.valid(i.root) {
		return out, errors.New("model observation requires a live import")
	}
	seen := make(map[*currentTimeController]bool)
	chain := func(c *currentTimeController, sys *CurrentSystemSample) error {
		for ; c != nil; c = c.next {
			if c.life.terminal || c.life.retired {
				return fmt.Errorf("terminal controller in live chain at record %d", c.record)
			}
			if seen[c] {
				break
			}
			seen[c] = true
			if out.Controllers == nil {
				out.Controllers = make(map[string]int)
			}
			out.Controllers[c.life.kind]++
			if sys != nil && c.life.kind == "NiPSysEmitterCtlr" {
				if c.particle == nil {
					return fmt.Errorf("emitter controller %d has no state", c.record)
				}
				sys.Emitters = append(sys.Emitters, c.observeEmitter())
			}
		}
		return nil
	}
	for ordinal, object := range i.occurrences {

		if object == -1 {
			out.Uninstantiated = append(out.Uninstantiated, ordinal)
			continue
		}
		if object < 0 || object >= len(i.tree.nodes) || i.tree.nodes[object] == nil {
			return out, fmt.Errorf("occurrence %d has no allocation at %d", ordinal, object)
		}
		node := i.tree.nodes[object]
		if life := node.effectLifetime; life != nil && life.terminal {

			if !life.retired || life.references != 0 || currentAVFxWidgetTerminalPending(life) {
				return out, fmt.Errorf("occurrence %d is still terminating at %s", ordinal, life.phase)
			}
			for index, parent := range i.tree.nodes {
				if i.tree.valid(index) && slices.Contains(parent.children, object) {
					return out, fmt.Errorf("live object %d owns retired occurrence %d", index, ordinal)
				}
			}
			out.Retired = append(out.Retired, ordinal)
			continue
		}
		if !i.tree.valid(object) {
			return out, fmt.Errorf("occurrence %d is not in the live tree", ordinal)
		}
		if node.replaced {
			out.Replaced = append(out.Replaced, ordinal)
			continue
		}
		out.Objects++
		if node.textureEffect() {
			effect := node.texture
			if effect == nil {
				return out, fmt.Errorf("texture effect %d has no current payload", object)
			}
			out.TextureEffects = append(out.TextureEffects, CurrentTextureEffectSample{
				Object: object, Record: int(node.record.Index), Type: effect.kind, Generation: effect.generation,
				Filter: effect.filter, Clamp: effect.clamp, Enabled: node.effectEnabled, Clip: effect.clip,
				Derived: effect.derivedObserved, Texture: effect.textureRecord, SourceObserved: effect.sourceTextureObserved,
				SourceBound: effect.sourceTexture.source != nil || effect.sourceTextureObservation != nil,
			})
		}
		if node.skin != nil {
			skin, err := i.tree.currentSkin(node.skin)
			if err != nil {
				return out, err
			}
			sample := CurrentSkinSample{Object: object, SourceLinks: len(skin.source.Bones), InstanceLinks: len(skin.bones), DataBones: -1, Partition: skin.partition != nil}
			if skin.data != nil {
				sample.DataBones = len(skin.data.value.Bones)
				sample.VertexWeights = skin.data.value.HasVertexWeights
			}
			out.Skins = append(out.Skins, sample)
		}
		var system *CurrentSystemSample
		if node.record != nil && (node.particle() || node.geometry != nil && node.geometry.data != nil && node.geometry.data.legacyParticles != nil) {
			sample := CurrentSystemSample{Object: object, Record: int(node.record.Index), Type: node.record.Type}
			for j, x := range node.bound.Center {
				sample.WorldBoundBits[j] = math.Float32bits(x)
			}
			sample.WorldBoundBits[3] = math.Float32bits(node.bound.Radius)
			if node.particle() {
				ref, err := i.tree.AVReference(object)
				if err != nil {
					return out, err
				}
				sample.Active, err = ref.ParticleSystemActiveCount()
				if err != nil {
					return out, err
				}
				if observer, ok := i.runtime.(currentEmissionObserver); ok {
					emission, err := observer.ObserveCurrentEmission(i, ordinal, node.geometry.particleData.Borrow())
					if err != nil {
						return out, err
					}
					sample.Emission = &emission
				}
			} else {
				sample.Active = node.geometry.data.legacyParticles.active
			}
			out.Systems = append(out.Systems, sample)
			system = &out.Systems[len(out.Systems)-1]
		}
		if err := chain(node.controller, system); err != nil {
			return out, err
		}
		if node.shader != nil && !node.shader.descriptor {
			state, err := i.tree.currentShaderState(node.shader)
			if err != nil {
				return out, err
			}
			if state.technique == nil {
				return out, fmt.Errorf("shader on object %d has no selected technique", object)
			}
			source := state.technique.Source()
			out.Shaders = append(out.Shaders, CurrentTechniqueSample{Object: object, Effect: source.Effect.Path, Technique: source.Technique, Implementation: state.implementation, Initialized: state.initialized})
		}
		if node.unitProperties == nil {
			continue
		}
		for _, link := range node.unitProperties.local {
			prop := link.physicalProperty()
			if prop == nil {
				continue
			}
			if err := chain(prop.controller, nil); err != nil {
				return out, err
			}
			if m := prop.material; m != nil {
				rgb := func(c NIFVec3) [3]uint32 {
					return [3]uint32{math.Float32bits(c.X), math.Float32bits(c.Y), math.Float32bits(c.Z)}
				}
				out.Materials = append(out.Materials, CurrentMaterialSample{Object: object, Record: link.record, Revision: prop.materialRevision, Diffuse: rgb(m.Diffuse), Emissive: rgb(m.Emissive), Alpha: math.Float32bits(m.Alpha), Glossiness: math.Float32bits(m.Glossiness)})
			}
		}
	}
	return out, nil
}
