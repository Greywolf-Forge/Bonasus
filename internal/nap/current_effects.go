// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
)

type CurrentLightScope uint8

const (
	CurrentLightsUnknown CurrentLightScope = iota
	CurrentLightsEmpty
	CurrentLightsPresent
	CurrentLightsSun
)

type currentLightReceiver interface {
	SetCurrentLightScope(int, CurrentLightScope) error
}

func (s *CurrentTree) LightScope(id int) (CurrentLightScope, error) {
	if !s.valid(id) {
		return CurrentLightsUnknown, errors.New("invalid CURRENT light receiver")
	}
	return s.nodes[id].lights, nil
}

func (s *CurrentTree) SetRootLightScope(scope CurrentLightScope) error {
	if !s.valid(s.root) || scope > CurrentLightsSun {
		return errors.New("invalid CURRENT root light binding")
	}
	s.nodes[s.root].rootSun, s.sunBank = nil, nil
	s.nodes[s.root].localLights = scope
	s.nodes[s.root].hasLocalLights = true
	return s.RefreshLightScopes(s.root)
}

func (s *CurrentTree) RefreshLightScopes(id int) (result error) {
	if !s.valid(id) {
		return errors.New("invalid CURRENT effect root")
	}
	var ancestors []int
	for parent := s.nodes[id].parent; parent >= 0; parent = s.nodes[parent].parent {
		ancestors = append(ancestors, parent)
	}
	scope := CurrentLightsEmpty
	binding := currentLightBinding{observed: true}
	env := currentEnvironmentScope{known: true}
	var ancestorOutput *currentEffectStateToken
	var ancestorFrame *currentExplicitEffectFrame
	op := new(currentExplicitEffectsOperation)
	defer func() {
		if op.meshStopped {
			result = op.finishReturn(result)
			return
		}
		if ancestorFrame != nil {
			result = errors.Join(result, ancestorFrame.releaseOutput())
		} else {
			result = errors.Join(result, releaseCurrentEffectState(ancestorOutput))
		}
	}()
	for i := len(ancestors) - 1; i >= 0; i-- {
		var err error
		scope, binding, env, err = s.foldEffectScopes(ancestors[i], scope, binding, env, false)
		if err != nil {
			return err
		}

		if err := releaseCurrentEffectState(ancestorOutput); err != nil {
			return err
		}
		ancestorOutput = binding.state
	}
	if ancestorOutput != nil {

		ancestorFrame = op.recordOutput(ancestorOutput)
	}
	return s.visitCurrentEffectsWithOperation(id, scope, binding, env, op, false)
}

func (s *CurrentTree) visitCurrentEffects(id int, parent CurrentLightScope, parentBinding currentLightBinding, parentEnv currentEnvironmentScope) error {
	return s.visitCurrentEffectsFromState(id, parent, parentBinding, parentEnv, nil)
}

func (s *CurrentTree) visitCurrentEffectsFromState(id int, parent CurrentLightScope, parentBinding currentLightBinding, parentEnv currentEnvironmentScope, direct *currentExplicitEffectsOperation) error {
	if direct != nil {
		return s.visitCurrentEffectsWithOperation(id, parent, parentBinding, parentEnv, direct, true)
	}
	op := new(currentExplicitEffectsOperation)
	err := s.visitCurrentEffectsWithOperation(id, parent, parentBinding, parentEnv, op, false)
	if op.meshStopped {
		return op.finishReturn(err)
	}
	return err
}

func (s *CurrentTree) visitCurrentEffectsWithOperation(id int, parent CurrentLightScope,
	parentBinding currentLightBinding, parentEnv currentEnvironmentScope,
	op *currentExplicitEffectsOperation, direct bool,
) error {
	active := make(map[*plotCurrentAV]bool)
	var visit func(*CurrentTree, int, CurrentLightScope, currentLightBinding, currentEnvironmentScope, bool) error
	visit = func(tree *CurrentTree, id int, parent CurrentLightScope,
		parentBinding currentLightBinding, parentEnv currentEnvironmentScope, retained bool,
	) (result error) {
		if !tree.valid(id) {
			return errors.New("invalid CURRENT Effects virtual receiver")
		}
		node := tree.nodes[id]
		mesh := node.record != nil && node.record.Type == "NiParticleMeshes"
		if mesh {
			retained = true
			defer func() {
				if result != nil {
					op.meshStopped = true
				}
			}()
			life, err := currentAVLifetimeOf(node)
			if err != nil {
				return err
			}
			if life.terminal {
				return unsupportedCurrent("legacy Mesh Effects reached a terminal AV")
			}
		}
		if active[node] {
			return unsupportedCurrent("CURRENT Effects reached an active AV cycle")
		}
		active[node] = true
		defer delete(active, node)
		if direct {
			if err := currentExplicitStateReceiver(node); err != nil {
				return err
			}
		}
		if node.record != nil && node.record.Type == "NiCamera" && node.camera != nil {
			return nil
		}
		var scope CurrentLightScope
		var binding currentLightBinding
		var env currentEnvironmentScope
		var frame *currentExplicitEffectFrame
		var err error
		if retained {
			scope, binding, env, frame, err = tree.foldCurrentExplicitEffectScopes(id, parent, parentBinding, parentEnv, op)
		} else {
			scope, binding, env, err = tree.foldEffectScopes(id, parent, parentBinding, parentEnv, true)
		}
		if err != nil {
			return err
		}
		if tree.IsNode(id) {
			if !retained {

				frame = op.recordOutput(binding.state)
				defer func() {
					if !op.meshStopped {
						result = errors.Join(result, frame.releaseOutput())
					}
				}()
			}
		} else if node.geometry != nil {
			if node.particle() || node.legacyParticle() || node.record.Type == "NiLines" {
				binding, env, err = tree.updateCurrentParticleEffects(node, binding, env)
				if err != nil {
					return err
				}
				if node.meshParticle() {
					if err := tree.updateCurrentMeshParticleEffects(node, scope, binding, env,
						func(target *CurrentTree, object int, lights CurrentLightScope, state currentLightBinding, environment currentEnvironmentScope) error {
							return visit(target, object, lights, state, environment, retained)
						}); err != nil {
						return err
					}
				}
			} else if err := setCurrentGeometryEffectState(node, binding.state); err != nil {
				return err
			}
		}
		node.lights, node.lightBinding, node.environment = scope, binding, env
		if mesh {

			ref, err := node.legacyMeshStateReceiver()
			if err != nil {
				return err
			}
			state, err := (CurrentAVReference{node: node}).PhysicalGeometryEffectState()
			if err != nil {
				return err
			}
			lights, binding, environment, err := currentExplicitEffectArgument(state)
			if err != nil {
				return err
			}
			target, object, err := ref.Resolve()
			if err != nil {
				return err
			}
			return visit(target, object, lights, binding, environment, true)
		}
		if node.particle() && node.origin != nil {
			if node.environment.known && node.environment.effect.node != nil {
				state, err := node.environment.effect.texture()
				if err != nil {
					return errors.New("CURRENT particle has an invalid environment binding")
				}
				if state.Value.Enabled {
					return unsupportedCurrent("CURRENT particle environment requires its material pass")
				}
			}
			if receiver, ok := node.origin.runtime.(currentLightReceiver); ok {
				if err := receiver.SetCurrentLightScope(node.occurrence, node.lights); err != nil {
					return err
				}
			}
		}
		if retained {
			if !tree.IsNode(id) {
				return nil
			}
			if err := tree.visitCurrentExplicitStateChildren(node, func(child int) error {
				return visit(tree, child, node.lights, node.lightBinding, node.environment, true)
			}); err != nil {
				return err
			}
			return frame.releaseOutput()
		}
		for _, child := range node.children {
			if child >= 0 {
				if err := visit(tree, child, node.lights, node.lightBinding, node.environment, false); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return visit(s, id, parent, parentBinding, parentEnv, direct)
}
