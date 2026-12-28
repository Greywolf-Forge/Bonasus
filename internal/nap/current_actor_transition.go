// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/pc24"
	"errors"
	"fmt"
	"math"
)

type CurrentSequenceTransition struct {
	Kind                       uint32
	Duration, TargetTime       float32
	Priority                   int8
	SourceWeight, TargetWeight float32
	ResetTargetTime            bool
}

func (a *CurrentActor) TransitionSequences(sourceID, targetID uint16, o CurrentSequenceTransition) (bool, error) {
	source, target := a.sequence(sourceID), a.sequence(targetID)
	if source == nil {
		return false, fmt.Errorf("%w %d", ErrAbsentAction, sourceID)
	}
	if target == nil {
		return false, fmt.Errorf("%w %d", ErrAbsentAction, targetID)
	}
	if !finite32(o.Duration) || !finite32(o.TargetTime) || !finite32(o.SourceWeight) || !finite32(o.TargetWeight) {
		return false, errors.New("CURRENT transition has a nonfinite input")
	}
	switch o.Kind {
	case 0:
		if _, err := a.StopSequence(sourceID, 0, true); err != nil {
			return false, err
		}
		duration := o.Duration
		if duration <= 0 {
			duration = math.Float32frombits(0x38d1b717)
		}
		accepted, err := a.ActivateSequence(sourceID, CurrentActivation{Priority: o.Priority, Weight: o.SourceWeight})
		if err != nil || !accepted {
			return false, err
		}
		accepted, err = a.ActivateSequence(targetID, CurrentActivation{Priority: o.Priority, Weight: o.TargetWeight, EaseIn: duration, Transition: true})
		if err != nil || !accepted {
			return false, err
		}
		if _, err := a.StopSequence(sourceID, duration, true); err != nil {
			return false, err
		}
		source.time.held = float32(pc24.Div(float64(source.time.mapped), float64(source.timingDefinition().Frequency)))
		target.time.held = float32(pc24.Div(float64(o.TargetTime), float64(target.timingDefinition().Frequency)))
		if !finite32(source.time.held) || !finite32(target.time.held) {
			return false, unsupportedCurrent("CURRENT transition held time is nonfinite")
		}
		return true, nil
	case 1:
		if _, err := a.StopSequence(sourceID, 0, true); err != nil {
			return false, err
		}
		accepted, err := a.ActivateSequence(sourceID, CurrentActivation{Priority: o.Priority, Weight: o.SourceWeight, EaseIn: o.Duration, Transition: true, LinkedSequence: &targetID})
		if err != nil || !accepted {
			return false, err
		}
		if target.time.phase != 0 {
			return false, nil
		}
		accepted, err = a.ActivateSequence(targetID, CurrentActivation{Priority: o.Priority, ResetTime: true, Weight: o.TargetWeight, EaseIn: o.Duration, Transition: true})
		if err != nil || !accepted {
			return false, err
		}
		source.time.phase = 6
		return true, nil
	case 2:
		if source.time.phase == 0 || target.time.phase != 0 {
			return false, nil
		}
		if _, err := a.StopSequence(sourceID, o.Duration, true); err != nil {
			return false, err
		}
		return a.ActivateSequence(targetID, CurrentActivation{Priority: o.Priority, ResetTime: o.ResetTargetTime, Weight: o.TargetWeight, EaseIn: o.Duration, Transition: true})
	default:
		return false, unsupportedCurrent("CURRENT transition kind %d requires its source sequence operation", o.Kind)
	}
}
