// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"slices"
)

type currentLightBinding struct {
	observed        bool
	objects         []CurrentEffectReference
	projectedLights []CurrentEffectReference
	projected       []CurrentEffectReference
	fogMap          CurrentEffectReference
	texturePresent  bool
	sun             *CurrentLightCapture
	captures        []*CurrentLightCapture
	state           *currentEffectStateToken
	foldOwner       *currentEffectStateSlot
}

type CurrentBoundLight struct {
	Object     int
	External   bool
	Identity   EffectIdentity
	Kind       DynamicEffectKind
	State      CurrentLightState
	provenance CurrentEffectProvenance
}

func (s *CurrentTree) CurrentLightBindings(receiver int) ([]CurrentBoundLight, error) {
	if s == nil || !s.valid(receiver) {
		return nil, errors.New("invalid CURRENT light binding receiver")
	}
	binding := s.nodes[receiver].lightBinding
	if !binding.observed {
		return nil, unsupportedCurrent("CURRENT receiver %d lacks a complete physical light binding", receiver)
	}
	result := make([]CurrentBoundLight, 0, len(binding.objects))
	for _, ref := range binding.objects {
		identity, err := ref.identity()
		if err != nil {
			return nil, err
		}
		kind, err := ref.kind()
		if err != nil {
			return nil, err
		}
		value, err := ref.light()
		if err != nil {
			return nil, err
		}
		object := s.localEffectObject(ref)
		result = append(result, CurrentBoundLight{Object: object, External: object < 0, Identity: identity, Kind: kind, State: value, provenance: ref.Provenance()})
	}
	captures := slices.Clone(binding.captures)
	if binding.sun != nil {
		captures = append(captures, binding.sun)
	}
	for _, capture := range captures {
		value, err := capture.Light()
		if err != nil {
			return nil, err
		}
		at := len(result)
		for index, local := range result {
			if local.Identity.issuer != value.Identity.issuer {
				return nil, errors.New("CURRENT captured and local lights have different process owners")
			}
			if local.Identity == value.Identity {
				return nil, unsupportedCurrent("CURRENT receiver contains both live and captured owners of one light")
			}
			if value.Identity.index < local.Identity.index {
				at = index
				break
			}
		}
		result = slices.Insert(result, at, value)
	}
	return result, nil
}

func (s *CurrentTree) insertCurrentLight(binding currentLightBinding, ref CurrentEffectReference) (currentLightBinding, error) {
	if ref.observation == nil && ref.node != nil && ref.node.effectIdentity.issuer == nil {
		binding.observed = false
		return binding, nil
	}
	var err error
	binding.objects, err = s.insertCurrentEffectList(binding.objects, ref)
	return binding, err
}

func (s *CurrentTree) insertCurrentEffectList(entries []CurrentEffectReference, ref CurrentEffectReference) ([]CurrentEffectReference, error) {
	identity, err := ref.identity()
	if err != nil {
		return entries, err
	}
	if s.effects == nil || identity.issuer != s.effects {
		return entries, errors.New("CURRENT effect-state list mixes process owners")
	}
	at := len(entries)
	for index, previous := range entries {
		prior, err := previous.identity()
		if err != nil || prior.issuer != identity.issuer {
			return entries, fmt.Errorf("CURRENT effect-state list has an invalid prior identity")
		}
		if prior.index == identity.index {
			return entries, nil
		}
		if identity.index < prior.index {
			at = index
			break
		}
	}
	return slices.Insert(entries, at, ref), nil
}

func (r CurrentEffectReference) lightClass() bool {
	if r.observation != nil {
		return r.observation.record != nil && r.observation.record.Light != nil
	}
	return r.node != nil && r.node.dynamicLight()
}

func cloneCurrentLightBindingState(binding currentLightBinding) (currentLightBinding, error) {
	binding.objects = slices.Clone(binding.objects)
	binding.projectedLights = slices.Clone(binding.projectedLights)
	binding.projected = slices.Clone(binding.projected)
	binding.captures = slices.Clone(binding.captures)
	state := newCurrentEffectStateToken()
	state.objects, state.projectedLights, state.projected = binding.objects, binding.projectedLights, binding.projected
	state.fogMap = binding.fogMap
	if binding.foldOwner != nil {
		if err := binding.foldOwner.set(state); err != nil {
			return binding, err
		}
	}
	binding.state = state
	return binding, nil
}
