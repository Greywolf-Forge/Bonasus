// SPDX-License-Identifier: MIT
package nap

import "errors"

type currentPlotPoseCall struct {
	revision     uint64
	failure      error
	baseUpdating bool
}

func (p *CurrentPlotExecution) beginPoseCall(publication *PlotMetadata, tree *CurrentTree) (*currentPlotExecutionState, *currentPlotPoseCall, error) {

	if p != nil && p.state != nil {
		if call := p.state.poseCall; call != nil {
			if call.failure == nil {
				call.failure = unsupportedCurrent("Plot POSE cannot reenter its reached Advance")
			}
			return nil, nil, call.failure
		}
	}
	state, err := p.requirePublication(publication, tree)
	if err != nil {
		return nil, nil, err
	}
	if err := state.requireIdleActors(); err != nil {
		return nil, nil, err
	}
	call := &currentPlotPoseCall{revision: state.revision}
	state.poseCall = call
	return state, call, nil
}

func (p *CurrentPlotExecution) checkPoseCall(publication *PlotMetadata, tree *CurrentTree, state *currentPlotExecutionState, call *currentPlotPoseCall) error {
	current, err := p.requirePublication(publication, tree)
	if err != nil {
		return err
	}
	if current != state || state.poseCall != call || state.revision != call.revision {
		return unsupportedCurrent("Plot POSE continuation changed its execution or graph revision")
	}
	return call.failure
}

func (p *CurrentPlotExecution) AdvanceActors(publication *PlotMetadata, tree *CurrentTree, seconds float32, prepare func() error, receive func(*CurrentActor, CurrentAnimationEvent) error) error {
	state, call, err := p.beginPoseCall(publication, tree)
	if err != nil {
		return err
	}
	defer func() {
		if state.poseCall == call {
			state.poseCall = nil
		}
	}()
	check := func() error { return p.checkPoseCall(publication, tree, state, call) }
	if prepare != nil {
		prepared := prepare()
		if err := errors.Join(prepared, check()); err != nil {
			return err
		}
	}
	err = publication.AdvanceCurrentActors(tree, seconds, func(actor *CurrentActor, event CurrentAnimationEvent) error {
		if err := check(); err != nil {
			return err
		}
		if receive == nil {
			return unsupportedCurrent("Plot Actor callback lacks its actual receiver")
		}
		received := receive(actor, event)

		return errors.Join(received, check())
	})
	return errors.Join(err, check())
}

func (p *CurrentPlotExecution) AdvanceBase(publication *PlotMetadata, tree *CurrentTree, seconds float32, animationDisabled bool, prepare func() error, sample CurrentTerrainSample) error {
	state, call, err := p.beginPoseCall(publication, tree)
	if err != nil {
		return err
	}
	defer func() {
		if state.poseCall == call {
			state.poseCall = nil
		}
	}()
	check := func() error { return p.checkPoseCall(publication, tree, state, call) }
	if prepare != nil {
		prepared := prepare()
		if err := errors.Join(prepared, check()); err != nil {
			return err
		}
	}
	guarded := sample
	if sample != nil {
		guarded = func(point [3]float32, followNormal, clampToWater bool) (float32, [3]float32, error) {
			if err := check(); err != nil {
				return 0, [3]float32{}, err
			}
			height, normal, sampled := sample(point, followNormal, clampToWater)
			return height, normal, errors.Join(sampled, check())
		}
	}
	call.baseUpdating = true
	err = publication.AdvanceCurrent(tree, seconds, animationDisabled, guarded)
	call.baseUpdating = false
	return errors.Join(err, check())
}
