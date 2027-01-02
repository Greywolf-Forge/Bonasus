// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"slices"

	"bonasusx5/internal/lsystem"
)

type CurrentEffectObservation struct {
	identity   EffectIdentity
	provenance CurrentEffectProvenance
	kind       DynamicEffectKind
	state      uint32
	world      lsystem.DefinitionTransform
	light      *CurrentLightState
	texture    *CurrentTextureEffectState
	record     *NIFRecordRange
	rig        *Rig
	exclusions []*plotCurrentAV
}

func (o *CurrentEffectObservation) Identity() EffectIdentity {
	if o == nil {
		return EffectIdentity{}
	}
	return o.identity
}

func (o *CurrentEffectObservation) Kind() DynamicEffectKind {
	if o == nil {
		return ""
	}
	return o.kind
}

func (o *CurrentEffectObservation) State() (uint32, error) {
	if o == nil {
		return 0, errors.New("missing CURRENT effect observation")
	}
	return o.state, nil
}

func (o *CurrentEffectObservation) World() (lsystem.DefinitionTransform, error) {
	if o == nil {
		return lsystem.DefinitionTransform{}, errors.New("missing CURRENT effect observation")
	}
	return o.world, nil
}

func (o *CurrentEffectObservation) Light() (CurrentLightState, error) {
	if o == nil || o.light == nil {
		return CurrentLightState{}, errors.New("CURRENT effect observation has no known Light payload")
	}
	return *copyCurrentLight(o.light), nil
}

func (o *CurrentEffectObservation) TextureEffect() (CurrentTextureEffectState, error) {
	if o == nil || o.texture == nil {
		return CurrentTextureEffectState{}, errors.New("CURRENT effect observation has no known TextureEffect payload")
	}
	return *o.texture, nil
}

type currentEffectObservationMemo struct {
	textures *currentSourceTextureMemo
	values   map[CurrentEffectReference]*CurrentEffectObservation
}

func (m *currentEffectObservationMemo) observe(ref CurrentEffectReference) (*CurrentEffectObservation, error) {
	if previous := m.values[ref]; previous != nil {
		return previous, nil
	}
	value, err := observeCurrentEffectWithTextures(ref, m.textures)
	if err != nil {
		return nil, err
	}
	if m.values == nil {
		m.values = make(map[CurrentEffectReference]*CurrentEffectObservation)
	}
	m.values[ref] = value
	return value, nil
}

func observeCurrentEffect(ref CurrentEffectReference) (*CurrentEffectObservation, error) {
	return observeCurrentEffectWithTextures(ref, new(currentSourceTextureMemo))
}

func observeCurrentEffectWithTextures(ref CurrentEffectReference, textures *currentSourceTextureMemo) (*CurrentEffectObservation, error) {
	if ref.observation != nil {
		if ref.observation.texture != nil {
			textures.capture(ref.observation.texture.SourceTexture)
		}
		return ref.observation, nil
	}
	kind, err := ref.kind()
	if err != nil {
		return nil, err
	}
	identity, err := ref.identity()
	if err != nil {
		return nil, err
	}
	if _, _, err := ref.retainedOwner(); err != nil {
		return nil, err
	}
	node := ref.node
	value := &CurrentEffectObservation{identity: identity, kind: kind, state: node.effectState,
		world: node.world, record: node.record, provenance: ref.Provenance()}
	if node.origin != nil {
		value.rig = node.origin.rig
		if light := node.origin.lightValues[int32(node.source)]; light != nil {
			value.light = currentLightAt(light, value.world.Translation)
		}
	}
	if node.texture != nil {
		state, err := node.texture.observeState(node, textures)
		if err != nil {
			return nil, err
		}
		value.texture = &state
	}

	for _, object := range node.effectExclusions {
		var target *plotCurrentAV
		if node.origin != nil && node.origin.tree != nil && node.origin.tree.valid(object) {
			target = node.origin.tree.nodes[object]
		}
		value.exclusions = append(value.exclusions, target)
	}
	return value, nil
}

func (s *CurrentTree) snapshotEffectReferences(source *CurrentTree, textures *currentSourceTextureMemo) error {
	objects := make(map[*plotCurrentAV]*plotCurrentAV, len(source.nodes))
	for object, node := range source.nodes {
		if node != nil {
			objects[node] = s.nodes[object]
		}
	}
	memo := make(map[CurrentEffectReference]*CurrentEffectObservation)
	var remap func(CurrentEffectReference) (CurrentEffectReference, error)
	remap = func(ref CurrentEffectReference) (CurrentEffectReference, error) {
		if ref.node == nil {
			return ref, nil
		}
		if copied := objects[ref.node]; copied != nil && ref.observation == nil {
			return CurrentEffectReference{node: copied}, nil
		}
		value := memo[ref]
		if value == nil {
			captured, err := observeCurrentEffectWithTextures(ref, textures)
			if err != nil {
				return CurrentEffectReference{}, err
			}
			copy := *captured
			copy.exclusions = slices.Clone(captured.exclusions)
			for index, target := range copy.exclusions {
				if mapped := objects[target]; mapped != nil {
					copy.exclusions[index] = mapped
				}
			}
			value = &copy
			memo[ref] = value
		}
		return CurrentEffectReference{node: ref.node, observation: value}, nil
	}
	remapList := func(links []CurrentEffectReference) ([]CurrentEffectReference, error) {
		out := make([]CurrentEffectReference, len(links))
		for index, ref := range links {
			mapped, err := remap(ref)
			if err != nil {
				return nil, err
			}
			out[index] = mapped
		}
		return out, nil
	}
	for object, node := range source.nodes {
		if node == nil {
			continue
		}
		copy := s.nodes[object]
		var err error
		copy.effectLinks, err = copyCurrentEffectLinks(node.effectLinks, remap)
		if err != nil {
			return err
		}
		copy.lightBinding.objects, err = remapList(node.lightBinding.objects)
		if err != nil {
			return err
		}
		copy.lightBinding.projectedLights, err = remapList(node.lightBinding.projectedLights)
		if err != nil {
			return err
		}
		copy.lightBinding.projected, err = remapList(node.lightBinding.projected)
		if err != nil {
			return err
		}
		copy.environment.effect, err = remap(node.environment.effect)
		if err != nil {
			return err
		}
		copy.lightBinding.fogMap, err = remap(node.lightBinding.fogMap)
		if err != nil {
			return err
		}
		copy.effectTargets = slices.Clone(node.effectTargets)
		for index, target := range copy.effectTargets {
			if mapped := objects[target]; mapped != nil {
				copy.effectTargets[index] = mapped
			}
		}
	}
	return nil
}
