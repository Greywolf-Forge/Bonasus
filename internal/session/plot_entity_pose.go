//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import "errors"

type plotParentPoseCalls struct {
	activeVisible func(uintptr) (bool, error)
	actors        func(float32) error
	base          func(float32) error
}

func (b *entityBinding) advancePlotParentPose(animationDisabled bool, calls plotParentPoseCalls) (err error) {
	if b != nil && b.plotFailure != nil {
		return b.plotFailure
	}
	if b == nil || b.Kind != PlotParentEntity || b.Removed {
		return errors.New("Parent POSE has no live Plot Parent")
	}
	if err := b.requirePlotContinuation(); err != nil {
		return err
	}
	body, serial := b.PlotBody, b.Serial
	b.plotPoseActive = true
	defer func() {
		b.plotPoseActive = false
		if b.plotFailure != nil {
			err = b.plotFailure
		} else if err != nil {
			b.plotFailure = err
		}
	}()
	after := func(actual error) error {
		if b.plotFailure != nil {
			return b.plotFailure
		}
		if actual != nil {
			return actual
		}
		if !b.plotPoseActive || b.Kind != PlotParentEntity || b.Removed ||
			b.Serial != serial || b.PlotBody != body {
			return errors.New("Parent POSE lost its borrowed entity BODY")
		}
		return nil
	}
	visible := func(plot uintptr) (bool, error) {
		if calls.activeVisible == nil {
			return false, errors.New("Parent POSE has no actual active-visible SDK receiver")
		}
		value, actual := calls.activeVisible(plot)
		return value, after(actual)
	}
	if !animationDisabled {
		if plot := b.sdk; plot != 0 {
			shown, err := visible(plot)
			if err != nil {
				return err
			}
			if shown {
				if calls.actors == nil {
					return errors.New("Parent POSE has no acknowledged Actor continuation")
				}
				if err := after(calls.actors(b.unitFields.PoseTime)); err != nil {
					return err
				}
			}
		}
	}
	plot := b.sdk
	if plot == 0 {
		return nil
	}
	shown, err := visible(plot)
	if err != nil || !shown {
		return err
	}
	if calls.base == nil {
		return errors.New("Parent POSE has no acknowledged Base continuation")
	}
	return after(calls.base(b.unitFields.PoseTime))
}
