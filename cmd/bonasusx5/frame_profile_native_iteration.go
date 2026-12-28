//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"time"

	"bonasusx5/internal/window"
)

type profileNativeIteration struct {
	Phase                        string
	Loading                      bool
	AttemptedSlot                int
	NativeReached                bool
	NativeEnterNS, NativeLeaveNS int64
	NativeOK, NativeStop         bool
	StepClosed                   bool
	StepError                    string `json:",omitempty"`
}

func (p *frameProfile) nativeIterationEnabled() bool {
	return p != nil && p.NativeIterations && !p.start.IsZero() && p.active.Load()
}

func (p *frameProfile) stepTimed(w *window.Window, iteration *time.Duration, phase string, loading bool) (bool, error, *profileNativeIteration) {
	if !p.nativeIterationEnabled() {
		closed, err := w.StepTimed(iteration)
		return closed, err, nil
	}
	var observed window.NativeIterationObservation
	closed, err := w.StepObserved(iteration, &observed)
	return closed, err, p.recordNativeIteration(observed, phase, loading, closed, err)
}

func (p *frameProfile) recordNativeIteration(observed window.NativeIterationObservation, phase string, loading, closed bool, err error) *profileNativeIteration {
	if !p.nativeIterationEnabled() {
		return nil
	}
	slot := len(p.Frames) + 1
	if loading {
		slot = len(p.LoadingFrames) + 1
	}
	value := &profileNativeIteration{
		Phase: phase, Loading: loading, AttemptedSlot: slot,
		NativeReached: observed.Reached, NativeOK: observed.NativeOK,
		NativeStop: observed.NativeStop, StepClosed: closed,
	}
	if observed.Reached {
		value.NativeEnterNS = observed.Enter.Sub(p.start).Nanoseconds()
		value.NativeLeaveNS = observed.Leave.Sub(p.start).Nanoseconds()
	}
	if err != nil {
		value.StepError = err.Error()
	}
	p.LastNativeAttempt = value
	if observed.Reached {
		p.LastReachedNativeAttempt = value
	}
	return value
}
