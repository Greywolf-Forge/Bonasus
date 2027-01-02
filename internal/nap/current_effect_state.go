// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

type currentEffectStateToken struct {
	references                          uint32
	terminal, retired                   bool
	objects, projectedLights, projected []CurrentEffectReference
	environment, fogMap                 CurrentEffectReference
}

func (b currentLightBinding) hasTextureSlots(env currentEnvironmentScope) bool {
	return len(b.projectedLights) != 0 || len(b.projected) != 0 || !env.effect.IsNull() || !b.fogMap.IsNull()
}

func (b currentLightBinding) publishEffectSlots(env currentEnvironmentScope) {
	if state := b.state; state != nil {
		state.objects, state.projectedLights, state.projected = b.objects, b.projectedLights, b.projected
		state.environment, state.fogMap = env.effect, b.fogMap
	}
}

type CurrentEffectStateIdentity struct{ state *currentEffectStateToken }

func (id CurrentEffectStateIdentity) IsNull() bool { return id.state == nil }

func (s *CurrentTree) CurrentEffectState(receiver int) (CurrentEffectStateIdentity, error) {
	if s == nil || !s.valid(receiver) {
		return CurrentEffectStateIdentity{}, errors.New("invalid CURRENT effect-state receiver")
	}
	node := s.nodes[receiver]
	if !node.lightBinding.observed || !node.environment.known {
		if state, known := currentConstructorNullGeometryEffectState(node); known {
			return state, nil
		}
		return CurrentEffectStateIdentity{}, unsupportedCurrent("CURRENT receiver %d lacks a complete physical effect-state observation", receiver)
	}
	if node.rootSun != nil && !s.IsNode(receiver) {

		return CurrentEffectStateIdentity{}, unsupportedCurrent("CURRENT non-Node root Sun requires its physical parent effect state")
	}
	return CurrentEffectStateIdentity{state: node.lightBinding.state}, nil
}

func currentConstructorNullGeometryEffectState(node *plotCurrentAV) (CurrentEffectStateIdentity, bool) {
	if node == nil || node.origin != nil || node.source != -1 || node.parent >= 0 ||
		node.effectSnapshot || node.replaced || node.record == nil ||
		(node.record.Type != "NiTriShape" && node.record.Type != "NiTriStrips" && node.record.Type != "NiLines") ||
		node.geometry == nil || node.geometry.state != nil || node.effectLifetime == nil ||
		node.effectLifetime.terminal || node.effectLifetime.retired {
		return CurrentEffectStateIdentity{}, false
	}
	binding := node.lightBinding
	if binding.observed || node.environment.known || binding.state != nil ||
		len(binding.objects) != 0 || binding.hasTextureSlots(node.environment) ||
		binding.texturePresent || binding.sun != nil || len(binding.captures) != 0 ||
		binding.foldOwner != nil ||
		node.rootSun != nil || node.hasLocalLights ||
		node.localLights != CurrentLightsUnknown || node.lights != CurrentLightsUnknown {
		return CurrentEffectStateIdentity{}, false
	}
	return CurrentEffectStateIdentity{state: node.geometry.state}, true
}

func newCurrentEffectStateToken() *currentEffectStateToken {
	return &currentEffectStateToken{}
}

func retainCurrentEffectState(state *currentEffectStateToken) error {
	if state == nil {
		return nil
	}
	if state.terminal {
		return unsupportedCurrent("DynamicEffectState is terminal")
	}
	if state.references == math.MaxUint32 {
		return unsupportedCurrent("DynamicEffectState DWORD count would overflow")
	}
	state.references++
	return nil
}
func releaseCurrentEffectState(state *currentEffectStateToken) error {
	if state == nil {
		return nil
	}
	if state.retired {
		return nil
	}
	if state.references == 0 {
		return unsupportedCurrent("DynamicEffectState has no releasable strong owner")
	}
	state.references--
	if state.references != 0 {
		return nil
	}
	state.terminal = true

	state.objects, state.projectedLights, state.projected = nil, nil, nil
	state.retired = true
	return nil
}

type currentEffectStateSlot struct{ state *currentEffectStateToken }

func (slot *currentEffectStateSlot) set(state *currentEffectStateToken) error {
	if slot.state == state {
		return nil
	}
	if err := releaseCurrentEffectState(slot.state); err != nil {
		return err
	}
	slot.state = state
	return retainCurrentEffectState(state)
}
func setCurrentGeometryEffectState(node *plotCurrentAV, state *currentEffectStateToken) error {
	if node == nil || node.geometry == nil {
		return unsupportedCurrent("Geometry effect-state store lacks its actual constructor")
	}
	if node.geometry.state == state {
		return nil
	}
	if err := releaseCurrentEffectState(node.geometry.state); err != nil {
		return err
	}
	node.geometry.state = state
	return retainCurrentEffectState(state)
}

func (s *CurrentTree) foldEffectScopes(id int, lights CurrentLightScope, binding currentLightBinding, env currentEnvironmentScope, copyState bool) (CurrentLightScope, currentLightBinding, currentEnvironmentScope, error) {
	if !s.IsNode(id) {
		return s.foldEffectScopesValue(id, lights, binding, env, copyState)
	}
	local := new(currentEffectStateSlot)
	if err := local.set(binding.state); err != nil {
		return lights, binding, env, err
	}
	binding.foldOwner = local
	lights, result, env, err := s.foldEffectScopesValue(id, lights, binding, env, copyState)
	result.foldOwner = nil
	if err != nil {
		return lights, result, env, errors.Join(err, local.set(nil))
	}
	if err := local.set(result.state); err != nil {
		return lights, result, env, err
	}
	result.publishEffectSlots(env)

	if err := retainCurrentEffectState(result.state); err != nil {
		return lights, result, env, err
	}
	return lights, result, env, local.set(nil)
}
