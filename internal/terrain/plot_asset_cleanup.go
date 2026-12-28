// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"

	"bonasusx5/internal/nap"
)

type PlotAcquisitionCleanupError struct {
	cause error
	steps []func() error
	next  int
	done  bool
}

func (e *PlotAcquisitionCleanupError) Error() string {
	if e == nil || e.cause == nil {
		return "Plot acquisition cleanup is pending"
	}
	return "Plot acquisition cleanup is pending: " + e.cause.Error()
}

func (e *PlotAcquisitionCleanupError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func (e *PlotAcquisitionCleanupError) FinishCleanup() error {
	if e == nil || e.done {
		return nil
	}
	for e.next < len(e.steps) {
		if err := e.steps[e.next](); err != nil {
			return err
		}
		e.next++
	}
	if err := finishPlotCleanupCause(e.cause); err != nil {
		return err
	}
	e.steps, e.done = nil, true
	return nil
}

func PlotCleanupPending(err error) bool {
	var cleanup interface{ FinishCleanup() error }
	return errors.As(err, &cleanup)
}

func finishPlotCleanupCause(cause error) error {
	switch e := cause.(type) {
	case interface{ FinishCleanup() error }:
		return e.FinishCleanup()
	case interface{ Unwrap() []error }:
		for _, child := range e.Unwrap() {
			if err := finishPlotCleanupCause(child); err != nil {
				return err
			}
		}
	case interface{ Unwrap() error }:
		return finishPlotCleanupCause(e.Unwrap())
	}
	return nil
}

func releasePlotCallers(cause error, pending bool, steps ...func() error) error {
	if len(steps) == 0 {
		return cause
	}

	var caller interface{ FinishCaller() error }
	if errors.As(cause, &caller) {
		steps = append([]func() error{caller.FinishCaller}, steps...)
	}
	e := &PlotAcquisitionCleanupError{cause: cause, steps: steps}
	if pending || PlotCleanupPending(cause) {
		return e
	}
	if err := e.FinishCleanup(); err != nil {
		e.cause = errors.Join(cause, err)
		return e
	}
	return cause
}

func ReleasePlotAcquisition(cause error, source *nap.AcquiredPlotSource) error {
	if source == nil {
		return cause
	}
	return releasePlotCallers(cause, false, source.ReleaseRoot)
}

func ReleasePlotAssetRoots(cause error, groups ...[]PlotAsset) error {
	var steps []func() error
	for _, rows := range groups {
		if len(rows) == 0 {
			continue
		}
		next := 0
		steps = append(steps, func() error {
			for next < len(rows) {
				row := &rows[next]
				if row.acquired != nil {
					if err := row.acquired.ReleaseRoot(); err != nil {
						return err
					}
					row.acquired = nil
				}
				next++
			}
			return nil
		})
	}
	return releasePlotCallers(cause, false, steps...)
}
