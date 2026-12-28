//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "plot_builder.h"
#include "plot_art.h"
#include "entities.h"
*/
import "C"

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/terrain"
)

func (h *services) plotLayoutRequired(p gamecore.Provider, b *entityBinding) (bool, error) {
	if b == nil || b.Kind != C.X5_PLOT_PARENT || b.Removed || b.sdk == 0 ||
		h.entities.byHolder[h.entities.bySDK[b.sdk]] != b {
		return false, errors.New("Plot TIME lost its live SDK association")
	}
	var required C.int
	var fail C.x5_failure
	if C.x5_plot_fact_v1(p.Handle, p.Base, C.uintptr_t(b.sdk), C.X5_PB_LAYOUT_REQUIRED, 0, &required, &fail) == 0 {
		return false, errors.New(C.GoString(&fail.text[0]))
	}
	if err := Check(p); err != nil {
		return false, err
	}
	return required != 0, nil
}

type plotEntityTimeCalls struct {
	layoutRequired func() (bool, error)
	capture        func(float32) (terrain.PlotDepartureCapture, error)
	apply          func([]*nap.CurrentActorGraphChange) error
	consumeDirty   func() error
	rebuild        func() error
	freeze         func() error
}

func (b *entityBinding) advancePlotTime(delta float32, calls plotEntityTimeCalls) (err error) {
	if !b.isPlotEntity() {
		return errors.New("Plot TIME lacks its physical Parent or Ground")
	}
	if b.plotFailure != nil {
		return b.plotFailure
	}
	if b.plotPoseActive || b.plotMaterializationActive || b.plotFrameActive {
		return b.requirePlotContinuation()
	}
	defer func() {
		if err != nil && b.plotFailure == nil {
			b.plotFailure = err
		}
	}()
	if err := b.unitFields.AdvanceTime(delta); err != nil {
		return err
	}
	if b.Kind == PlotGroundEntity {
		return nil
	}
	if !b.plotPending {
		if calls.layoutRequired == nil {
			return errors.New("Plot TIME has no actual ordered layout predicate")
		}
		required, err := calls.layoutRequired()
		if err != nil {
			return err
		}
		if required {
			b.plotPending = true
			if b.plotDelay <= 0 && b.plotVisible.improvement != -1 {
				if calls.capture == nil {
					return errors.New("Plot TIME has no actual departure Capture")
				}
				captured, err := calls.capture(b.plotDelay)
				b.plotDeparture, b.plotDelay = captured, captured.Delay
				b.plotApplyPending = len(captured.Changes) != 0
				if err != nil {
					return err
				}
				if b.plotApplyPending {
					if calls.apply == nil {
						return errors.New("Plot TIME has no actual frozen-change Apply receiver")
					}
					if err := calls.apply(captured.Changes); err != nil {
						return err
					}
					b.plotApplyPending = false
				}
			}
		}
	}
	if b.plotPending {
		if calls.consumeDirty == nil {
			return errors.New("Plot TIME has no actual SDK layout-state suffix")
		}
		if err := calls.consumeDirty(); err != nil {
			return err
		}
		if b.plotDelay >= 0 {
			b.plotDelay = float32(pc24.Sub(float64(b.plotDelay), float64(delta)))
			return nil
		}
		if calls.rebuild == nil {
			return errors.New("plot time update did not finish")
		}
		if err := calls.rebuild(); err != nil {
			return err
		}
		b.plotPending = false
	}
	if calls.freeze == nil {
		return errors.New("Plot TIME has no actual Option5/freeze suffix")
	}
	return calls.freeze()
}

func (h *services) plotTimeOperations(p gamecore.Provider, b *entityBinding, rebuild, freeze func() error) plotEntityTimeCalls {
	return plotEntityTimeCalls{
		layoutRequired: func() (bool, error) { return h.plotLayoutRequired(p, b) },
		capture: func(delay float32) (terrain.PlotDepartureCapture, error) {
			if b == nil || b.PlotBody == nil || b.PlotBody.Published == nil {
				return terrain.PlotDepartureCapture{Delay: delay, Index: -1}, errors.New("Plot departure lost its actual published layout")
			}
			return b.plotCurrent.CaptureDeparture(b.PlotBody.Published.Current, delay)
		},
		apply: func(changes []*nap.CurrentActorGraphChange) error { return h.applyPlotActorChanges(p, b, changes) },
		consumeDirty: func() error {
			if b == nil || b.sdk == 0 || h.entities.byHolder[h.entities.bySDK[b.sdk]] != b {
				return errors.New("Plot layout suffix lost its actual SDK association")
			}
			var fail C.x5_failure
			if C.x5_plot_consume_dirty_v1(p.Handle, p.Base, C.uintptr_t(b.sdk), &fail) == 0 {
				return errors.New(C.GoString(&fail.text[0]))
			}
			return Check(p)
		},
		rebuild: rebuild,
		freeze:  freeze,
	}
}
