// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"slices"
)

type CurrentPropertyStateReference struct{ state *currentPropertyState }

func (r CurrentPropertyStateReference) IsNull() bool { return r.state == nil }
func (r CurrentPropertyStateReference) Retain() error {
	if r.state == nil {
		return nil
	}
	return retainCurrentPropertyState(r.state)
}
func (r CurrentPropertyStateReference) Release() error {
	if r.state == nil {
		return nil
	}
	return releaseCurrentPropertyState(r.state)
}

type CurrentEffectStateReference struct {
	state      *currentEffectStateToken
	projection *currentExplicitEffectProjection
}

type currentExplicitEffectProjection struct {
	lights      CurrentLightScope
	binding     currentLightBinding
	environment currentEnvironmentScope
}

func (r CurrentEffectStateReference) IsNull() bool { return r.state == nil }
func (r CurrentEffectStateReference) Identity() CurrentEffectStateIdentity {
	return CurrentEffectStateIdentity{state: r.state}
}
func (r CurrentEffectStateReference) Retain() error {
	return retainCurrentEffectState(r.state)
}
func (r CurrentEffectStateReference) Release() error {
	return releaseCurrentEffectState(r.state)
}

func currentExplicitStateGeometry(r CurrentAVReference) (*plotCurrentAV, error) {
	life, err := currentAVLifetimeOf(r.node)
	if err != nil {
		return nil, err
	}
	if life.terminal {
		return nil, unsupportedCurrent("explicit state read reached a terminal Geometry")
	}
	if r.node.geometry == nil {
		return nil, unsupportedCurrent("explicit state read requires its actual Geometry")
	}
	return r.node, nil
}

func (r CurrentAVReference) PhysicalGeometryPropertyState() (CurrentPropertyStateReference, error) {
	node, err := currentExplicitStateGeometry(r)
	if err != nil {
		return CurrentPropertyStateReference{}, err
	}
	if node.geometryProperties == nil {
		return CurrentPropertyStateReference{}, unsupportedCurrent("explicit state read lacks physical Geometry+AC storage")
	}
	return CurrentPropertyStateReference{state: node.geometryProperties.value}, nil
}

func (r CurrentAVReference) PhysicalGeometryEffectState() (CurrentEffectStateReference, error) {
	node, err := currentExplicitStateGeometry(r)
	if err != nil {
		return CurrentEffectStateReference{}, err
	}
	ref := CurrentEffectStateReference{state: node.geometry.state}
	if ref.state == nil {
		return ref, nil
	}
	binding := node.lightBinding
	if binding.state == ref.state && binding.observed && node.environment.known &&
		node.lights != CurrentLightsUnknown && binding.foldOwner == nil && node.rootSun == nil {
		ref.projection = &currentExplicitEffectProjection{
			lights: node.lights, binding: binding, environment: node.environment,
		}
	}
	return ref, nil
}

func currentExplicitStateReceiver(node *plotCurrentAV) error {
	life, err := currentAVLifetimeOf(node)
	if err != nil {
		return err
	}
	if life.terminal {
		return unsupportedCurrent("explicit state virtual call reached a terminal AV")
	}
	if node.record.Type != "NiNode" && node.record.Type != "NiTriShape" && node.record.Type != "NiParticleMeshes" {
		return unsupportedCurrent("explicit state virtual receiver %s is not qualified", node.record.Type)
	}
	return nil
}

func (r CurrentAVReference) UpdatePropertiesFromState(incoming CurrentPropertyStateReference) error {
	tree, object, err := r.Resolve()
	if err != nil {
		return err
	}
	op := new(currentPropertyPreparation)
	err = tree.visitCurrentProperties(object, incoming.state, op, true)
	if err != nil && op.pending == nil {

		op.pending = err
	}
	return op.finishReturn(err)
}

func (r CurrentAVReference) UpdateEffectsFromState(incoming CurrentEffectStateReference) error {
	tree, object, err := r.Resolve()
	if err != nil {
		return err
	}
	if err := currentExplicitStateReceiver(r.node); err != nil {
		return err
	}
	lights, binding, environment, err := currentExplicitEffectArgument(incoming)
	if err != nil {
		return err
	}
	op := new(currentExplicitEffectsOperation)
	err = tree.visitCurrentEffectsFromState(object, lights, binding, environment, op)
	return op.finishReturn(err)
}

func currentExplicitEffectArgument(incoming CurrentEffectStateReference) (CurrentLightScope, currentLightBinding, currentEnvironmentScope, error) {
	if incoming.state == nil {
		return CurrentLightsEmpty, currentLightBinding{observed: true}, currentEnvironmentScope{known: true}, nil
	}
	projection := incoming.projection
	if incoming.state.terminal || incoming.state.retired || projection == nil ||
		projection.binding.state != incoming.state || !projection.binding.observed ||
		!projection.environment.known || projection.binding.foldOwner != nil {
		return CurrentLightsUnknown, currentLightBinding{}, currentEnvironmentScope{}, unsupportedCurrent("explicit v64 requires its captured B0 state's complete projection")
	}

	if !slices.Equal(projection.binding.objects, incoming.state.objects) ||
		!slices.Equal(projection.binding.projectedLights, incoming.state.projectedLights) ||
		!slices.Equal(projection.binding.projected, incoming.state.projected) ||
		projection.binding.fogMap != incoming.state.fogMap ||
		projection.environment.effect != incoming.state.environment {
		return CurrentLightsUnknown, currentLightBinding{}, currentEnvironmentScope{}, unsupportedCurrent("explicit v64 captured projection no longer matches its B0 state")
	}
	return projection.lights, projection.binding, projection.environment, nil
}

func (s *CurrentTree) visitCurrentExplicitStateChildren(node *plotCurrentAV, visit func(int) error) error {
	for slot := 0; ; slot++ {
		if !node.childStorageKnown || len(node.children) > int(node.childCapacity) {
			return unsupportedCurrent("explicit state Node lacks its physical child high-water")
		}
		if slot >= len(node.children) {
			return nil
		}
		child := node.children[slot]
		if child >= 0 {
			if err := visit(child); err != nil {
				return err
			}
		}
	}
}

type currentExplicitEffectFrame struct {
	local              *currentEffectStateSlot
	localPendingRetain bool
	output             *currentEffectStateToken
	outputHeld         bool
	scope              CurrentLightScope
	binding            currentLightBinding
	environment        currentEnvironmentScope
}

type currentExplicitEffectsOperation struct {
	frames      []*currentExplicitEffectFrame
	meshStopped bool
}

type CurrentExplicitEffectCleanupError struct {
	cause error
	op    *currentExplicitEffectsOperation
}

func (e *CurrentExplicitEffectCleanupError) Error() string {
	return fmt.Sprintf("CURRENT explicit Effects locals pending: %v", e.cause)
}
func (e *CurrentExplicitEffectCleanupError) Unwrap() error { return e.cause }

func (e *CurrentExplicitEffectCleanupError) FinishCleanup() error {
	if e == nil || e.op == nil {
		return nil
	}
	for n := len(e.op.frames) - 1; n >= 0; n-- {
		frame := e.op.frames[n]

		if frame.localPendingRetain {
			if err := retainCurrentEffectState(frame.local.state); err != nil {
				return err
			}
			frame.localPendingRetain = false
		}
		if err := frame.setLocal(nil); err != nil {
			return err
		}
		if err := frame.releaseOutput(); err != nil {
			return err
		}
	}
	return nil
}

func (op *currentExplicitEffectsOperation) recordOutput(state *currentEffectStateToken) *currentExplicitEffectFrame {
	frame := &currentExplicitEffectFrame{
		local: new(currentEffectStateSlot), output: state, outputHeld: state != nil,
	}
	op.frames = append(op.frames, frame)
	return frame
}

func (op *currentExplicitEffectsOperation) finishReturn(cause error) error {
	if cause != nil && len(op.frames) != 0 {
		return &CurrentExplicitEffectCleanupError{cause: cause, op: op}
	}
	return cause
}

func (frame *currentExplicitEffectFrame) setLocal(state *currentEffectStateToken) error {
	old := frame.local.state
	err := frame.local.set(state)
	if err != nil && old != state && frame.local.state == state && state != nil {
		frame.localPendingRetain = true
	}
	return err
}

func (frame *currentExplicitEffectFrame) releaseOutput() error {
	if !frame.outputHeld {
		return nil
	}
	if err := releaseCurrentEffectState(frame.output); err != nil {
		return err
	}
	frame.outputHeld = false
	return nil
}

func (s *CurrentTree) foldCurrentExplicitEffectScopes(id int, lights CurrentLightScope,
	binding currentLightBinding, env currentEnvironmentScope, op *currentExplicitEffectsOperation,
) (CurrentLightScope, currentLightBinding, currentEnvironmentScope, *currentExplicitEffectFrame, error) {
	if !s.IsNode(id) {
		lights, binding, env, err := s.foldEffectScopesValue(id, lights, binding, env, true)
		return lights, binding, env, nil, err
	}
	frame := &currentExplicitEffectFrame{
		local: new(currentEffectStateSlot), scope: lights, binding: binding, environment: env,
	}
	op.frames = append(op.frames, frame)
	if err := frame.setLocal(binding.state); err != nil {
		return lights, binding, env, frame, err
	}
	binding.foldOwner = frame.local
	lights, result, env, err := s.foldEffectScopesValue(id, lights, binding, env, true)
	result.foldOwner = nil
	frame.scope, frame.binding, frame.environment = lights, result, env
	if err != nil {
		return lights, result, env, frame, err
	}
	if err := frame.setLocal(result.state); err != nil {
		return lights, result, env, frame, err
	}
	result.publishEffectSlots(env)

	frame.output = result.state
	if err := retainCurrentEffectState(result.state); err != nil {
		return lights, result, env, frame, err
	}
	frame.outputHeld = result.state != nil
	if err := frame.setLocal(nil); err != nil {
		return lights, result, env, frame, err
	}
	return lights, result, env, frame, nil
}
