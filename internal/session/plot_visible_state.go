//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "plot_builder.h"
*/
import "C"

import (
	"errors"

	"bonasusx5/internal/gamecore"
)

type plotVisibleState = C.x5_plot_visible_state

func newPlotVisibleState() plotVisibleState {

	return plotVisibleState{bonus: -1, improvement: -1}
}

type plotVisibleStateCalls struct {
	bonus       func(*plotVisibleState) error
	forceTrees  func() error
	improvement func(*plotVisibleState) error
}

func (b *entityBinding) updatePlotVisibleState(calls plotVisibleStateCalls) (visible bool, err error) {
	if b == nil || b.Kind != PlotParentEntity || b.Removed {
		return false, errors.New("visible state has no live Plot Parent")
	}
	if b.plotFailure != nil {
		return false, b.plotFailure
	}
	defer func() {
		if err != nil && b.plotFailure == nil {
			b.plotFailure = err
		}
	}()
	oldBonus := b.plotVisible.bonus
	if calls.bonus == nil {
		return false, errors.New("Plot has no actual visible Bonus getter")
	}
	if err := calls.bonus(&b.plotVisible); err != nil {
		return false, err
	}
	if oldBonus != b.plotVisible.bonus {
		if calls.forceTrees == nil {
			return false, errors.New("changed Bonus has no actual tree-offset receiver")
		}
		if err := calls.forceTrees(); err != nil {
			return false, err
		}
	}
	if calls.improvement == nil {
		return false, errors.New("Plot has no actual visible Improvement getter")
	}
	if err := calls.improvement(&b.plotVisible); err != nil {
		return false, err
	}
	return b.plotVisible.bonus != -1 || b.plotVisible.improvement != -1, nil
}

func (h *services) requirePlotVisibleOwner(p gamecore.Provider, b *entityBinding) error {
	if err := Check(p); err != nil {
		return err
	}
	if activeClient.Load().host != h || b == nil || b.Kind != PlotParentEntity ||
		b.Removed || b.sdk == 0 || h.entities.byHolder[h.entities.bySDK[b.sdk]] != b {
		return errors.New("visible state lost its actual SDK Plot association")
	}
	return nil
}

func (h *services) refreshPlotVisibleState(p gamecore.Provider, b *entityBinding) (bool, error) {
	if err := h.requirePlotVisibleOwner(p, b); err != nil {
		return false, err
	}
	return b.updatePlotVisibleState(plotVisibleStateCalls{
		bonus: func(state *plotVisibleState) error {
			if err := h.requirePlotVisibleOwner(p, b); err != nil {
				return err
			}
			var fail C.x5_failure
			if C.x5_plot_visible_bonus_v1(p.Handle, p.Base, C.uintptr_t(b.sdk), state, &fail) == 0 {
				return errors.New(C.GoString(&fail.text[0]))
			}
			return h.requirePlotVisibleOwner(p, b)
		},
		forceTrees: func() error {
			if err := h.requirePlotVisibleOwner(p, b); err != nil {
				return err
			}
			var x, y C.int
			var fail C.x5_failure
			if C.x5_plot_tree_position_v1(p.Handle, p.Base, C.uintptr_t(b.sdk), &x, &y, &fail) == 0 {
				return errors.New(C.GoString(&fail.text[0]))
			}
			if err := h.requirePlotVisibleOwner(p, b); err != nil {
				return err
			}
			return h.forceTreeOffsets(int(x), int(y))
		},
		improvement: func(state *plotVisibleState) error {
			if err := h.requirePlotVisibleOwner(p, b); err != nil {
				return err
			}
			var fail C.x5_failure
			if C.x5_plot_visible_improvement_v1(p.Handle, p.Base, C.uintptr_t(b.sdk), state, &fail) == 0 {
				return errors.New(C.GoString(&fail.text[0]))
			}
			return h.requirePlotVisibleOwner(p, b)
		},
	})
}
