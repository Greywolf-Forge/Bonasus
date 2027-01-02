// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"iter"
)

func (s *CurrentTree) currentProjectedEffects(receiver int) ([]CurrentEffectReference, error) {
	if _, err := s.CurrentEffectState(receiver); err != nil {
		return nil, err
	}
	binding := s.nodes[receiver].lightBinding
	if binding.state == nil && (len(binding.projectedLights) != 0 || len(binding.projected) != 0 || !binding.fogMap.IsNull()) {
		return nil, unsupportedCurrent("CURRENT projected effects lack their physical receiver state")
	}
	return binding.projected, nil
}

func (s *CurrentTree) CurrentProjectedEffectReferences(receiver int) iter.Seq2[CurrentEffectReference, error] {
	return func(yield func(CurrentEffectReference, error) bool) {
		entries, err := s.currentProjectedEffects(receiver)
		if err != nil {
			yield(CurrentEffectReference{}, err)
			return
		}
		for _, ref := range entries {
			if _, _, err := ref.Resolve(); err != nil {
				yield(CurrentEffectReference{}, err)
				return
			}
			if !yield(ref, nil) {
				return
			}
		}
	}
}

func (s *CurrentTree) CurrentProjectedEffectObservations(receiver int) ([]*CurrentEffectObservation, error) {
	entries, err := s.currentProjectedEffects(receiver)
	if err != nil {
		return nil, err
	}
	return observeProjectedShadows(entries, &currentEffectObservationMemo{textures: new(currentSourceTextureMemo)})
}

func (s *CurrentTree) CurrentProjectedDrawEffects(receiver int) ([]*CurrentEffectObservation, error) {
	return s.currentProjectedEffectObservations(receiver, &currentEffectObservationMemo{textures: new(currentSourceTextureMemo)})
}

func (s *CurrentTree) currentProjectedEffectObservations(receiver int, memo *currentEffectObservationMemo) ([]*CurrentEffectObservation, error) {
	entries, err := s.currentProjectedEffects(receiver)
	if err != nil {
		return nil, err
	}
	b := s.nodes[receiver].lightBinding
	for _, ref := range b.projectedLights {
		if err := ref.requireDisabledFixedStage("projected light"); err != nil {
			return nil, err
		}
	}
	if !b.fogMap.IsNull() {
		if err := b.fogMap.requireDisabledFixedStage("fog map"); err != nil {
			return nil, err
		}
	}
	return observeProjectedShadows(entries, memo)
}

func (ref CurrentEffectReference) requireDisabledFixedStage(stage string) error {
	if kind, err := ref.kind(); err != nil {
		return err
	} else if kind != DynamicTextureEffect {
		return errors.New("invalid effect in a texture stage")
	}
	var enabled bool
	if ref.observation != nil {
		value, err := ref.observation.TextureEffect()
		if err != nil {
			return err
		}
		enabled = value.Value.Enabled
	} else {
		enabled = ref.node.effectEnabled
	}
	if enabled {
		return unsupportedCurrent("enabled %s needs its own fixed material stage", stage)
	}
	return nil
}

func observeProjectedShadows(entries []CurrentEffectReference, memo *currentEffectObservationMemo) ([]*CurrentEffectObservation, error) {
	result := make([]*CurrentEffectObservation, 0, len(entries))
	for _, ref := range entries {
		value, err := memo.observe(ref)
		if err != nil {
			return nil, err
		}
		result = append(result, value)
	}
	return result, nil
}

func (s *CurrentTree) excludeCurrentEffectState(receiver int, incoming currentLightBinding, inherited currentEnvironmentScope) (currentLightBinding, currentEnvironmentScope, error) {
	result, env := incoming, inherited
	cloned := false
	exclude := func(ref CurrentEffectReference) error {
		excluded, err := ref.excludes(s.nodes[receiver])
		if err != nil || !excluded {
			return err
		}
		if !cloned {
			result, err = cloneCurrentLightBindingState(incoming)
			if err != nil {
				return err
			}
			cloned = true
		}
		result, env, err = s.removeCurrentEffectState(result, env, ref)
		return err
	}
	for _, ref := range incoming.objects {
		if !ref.lightClass() {
			return result, env, errors.New("CURRENT receiver binding contains an invalid light")
		}
		if err := exclude(ref); err != nil {
			return result, env, err
		}
	}
	for _, list := range [][]CurrentEffectReference{incoming.projectedLights, incoming.projected} {
		for _, ref := range list {
			if err := exclude(ref); err != nil {
				return result, env, err
			}
		}
	}

	for _, ref := range []CurrentEffectReference{inherited.effect, incoming.fogMap} {
		if !ref.IsNull() {
			if err := exclude(ref); err != nil {
				return result, env, err
			}
		}
	}
	return result, env, nil
}

func (s *CurrentTree) removeCurrentEffectState(binding currentLightBinding, env currentEnvironmentScope, ref CurrentEffectReference) (currentLightBinding, currentEnvironmentScope, error) {
	kind, err := ref.kind()
	if err != nil {
		return binding, env, err
	}
	if kind != DynamicTextureEffect {
		binding.objects, err = s.removeCurrentEffectList(binding.objects, ref)
		return binding, env, err
	}
	selector, err := ref.textureEffectType()
	if err != nil {
		return binding, env, err
	}
	switch selector {
	case 0:
		binding.projectedLights, err = s.removeCurrentEffectList(binding.projectedLights, ref)
	case 1:
		binding.projected, err = s.removeCurrentEffectList(binding.projected, ref)
	case 2:
		if env.effect.node == ref.node {
			env.effect = CurrentEffectReference{}
		}
	case 3:
		if binding.fogMap.node == ref.node {
			binding.fogMap = CurrentEffectReference{}
		}
	default:

	}
	if err != nil {
		return binding, env, err
	}

	binding.texturePresent = binding.hasTextureSlots(env)
	return binding, env, nil
}

func (s *CurrentTree) removeCurrentEffectList(entries []CurrentEffectReference, ref CurrentEffectReference) ([]CurrentEffectReference, error) {
	identity, err := ref.identity()
	if err != nil {
		return entries, err
	}
	if s.effects == nil || identity.issuer != s.effects {
		return entries, errors.New("CURRENT effect-state list mixes process owners")
	}
	for index, previous := range entries {
		prior, err := previous.identity()
		if err != nil || prior.issuer != identity.issuer {
			return entries, errors.New("CURRENT effect-state list has an invalid prior identity")
		}
		if identity.index < prior.index {
			break
		}
		if identity.index == prior.index {
			copy(entries[index:], entries[index+1:])
			clear(entries[len(entries)-1:])
			return entries[:len(entries)-1], nil
		}
	}
	return entries, nil
}
