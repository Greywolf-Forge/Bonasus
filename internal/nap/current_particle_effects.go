// SPDX-License-Identifier: MIT
package nap

import (
	"cmp"
	"slices"
)

func (s *CurrentTree) updateCurrentParticleEffects(node *plotCurrentAV, incoming currentLightBinding, inherited currentEnvironmentScope) (currentLightBinding, currentEnvironmentScope, error) {

	node.lights = CurrentLightsUnknown
	node.lightBinding = currentLightBinding{state: node.geometry.state}
	node.environment = currentEnvironmentScope{}
	state := incoming.state
	if state == nil || len(state.projectedLights) == 0 && len(state.projected) == 0 && state.environment.IsNull() && state.fogMap.IsNull() {

		if err := setCurrentGeometryEffectState(node, state); err != nil {
			return currentLightBinding{}, currentEnvironmentScope{}, err
		}
		return incoming, inherited, nil
	}
	fresh := newCurrentEffectStateToken()
	if err := setCurrentGeometryEffectState(node, fresh); err != nil {
		return currentLightBinding{}, currentEnvironmentScope{}, err
	}

	filtered := currentLightBinding{state: fresh}
	node.lightBinding = filtered

	entries, err := particleEffectLightEntries(state.objects, incoming)
	if err != nil {
		return filtered, currentEnvironmentScope{}, err
	}
	for _, entry := range entries {
		if entry.capture != nil {
			capture := entry.capture
			if capture.value.Identity.issuer != s.effects || !capture.exclusionsEmpty {
				return filtered, currentEnvironmentScope{}, unsupportedCurrent("Particle Effects reached an invalid captured light owner")
			}
			if entry.sun {
				filtered.sun = capture
			} else {
				filtered, err = insertCapturedLight(filtered, capture)
			}
		} else {
			filtered.objects, err = s.insertCurrentEffectList(filtered.objects, entry.ref)
		}
		fresh.objects = filtered.objects
		node.lightBinding = filtered
		if err != nil {
			return filtered, currentEnvironmentScope{}, err
		}
	}
	filtered.observed = incoming.observed
	return filtered, currentEnvironmentScope{known: inherited.known}, nil
}

type particleEffectLightEntry struct {
	index   int32
	ref     CurrentEffectReference
	capture *CurrentLightCapture
	sun     bool
}

func particleEffectLightEntries(objects []CurrentEffectReference, incoming currentLightBinding) ([]particleEffectLightEntry, error) {
	entries := make([]particleEffectLightEntry, 0, len(objects)+len(incoming.captures)+1)
	for _, ref := range objects {
		var index int32
		if ref.observation != nil {
			index = ref.observation.identity.index
		} else if ref.node != nil {
			index = ref.node.effectIdentity.index
		} else {
			return nil, unsupportedCurrent("Particle Effects input has an unorderable NULL light payload")
		}
		entries = append(entries, particleEffectLightEntry{index: index, ref: ref})
	}
	for _, capture := range incoming.captures {
		if capture == nil {
			return nil, unsupportedCurrent("Particle Effects input has an unorderable NULL light capture")
		}
		entries = append(entries, particleEffectLightEntry{index: capture.value.Identity.index, capture: capture})
	}
	if incoming.sun != nil {
		entries = append(entries, particleEffectLightEntry{index: incoming.sun.value.Identity.index, capture: incoming.sun, sun: true})
	}
	slices.SortStableFunc(entries, func(a, b particleEffectLightEntry) int { return cmp.Compare(a.index, b.index) })
	return entries, nil
}

type CurrentParticleEffectsMembers interface {
	ParticleEffectsNode() (CurrentAVReference, error)
}

func (s *CurrentTree) updateCurrentMeshParticleEffects(node *plotCurrentAV, scope CurrentLightScope,
	binding currentLightBinding, env currentEnvironmentScope,
	visit func(*CurrentTree, int, CurrentLightScope, currentLightBinding, currentEnvironmentScope) error,
) error {
	if node.geometry.particleData == nil {
		return unsupportedCurrent("mesh effects require system data")
	}
	members, err := node.geometry.particleData.Borrow().Members()
	if err != nil {
		return err
	}
	receiver, ok := members.(CurrentParticleEffectsMembers)
	if !ok {
		return unsupportedCurrent("mesh effects require a mesh node")
	}
	ref, err := receiver.ParticleEffectsNode()
	if err != nil {
		return err
	}
	tree, object, err := ref.Resolve()
	if err != nil {
		return err
	}
	if !tree.IsNode(object) {
		return unsupportedCurrent("Mesh Effects Data+68 is not its actual NiNode")
	}
	return visit(tree, object, scope, binding, env)
}
