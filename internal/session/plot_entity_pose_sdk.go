//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "world_flag.h"
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
)

func (h *services) plotParentActiveVisible(p gamecore.Provider, b *entityBinding, plot uintptr) (bool, error) {
	check := func() error {
		if err := Check(p); err != nil {
			return err
		}
		client := activeClient.Load()
		if h == nil || client == nil || client.host != h || b == nil ||
			b.Kind != PlotParentEntity || b.Removed || plot == 0 || b.sdk != plot {
			return errors.New("Parent visibility lost its actual SDK association")
		}
		holder := h.entities.plotHolders[b.Serial]
		if holder == nil || h.entities.byHolder[holder] != b || h.entities.bySDK[plot] != holder {
			return errors.New("Parent visibility lost its physical holder")
		}
		return nil
	}
	if err := check(); err != nil {
		return false, err
	}
	var visible C.int
	var failure C.x5_failure
	if C.x5_flag_active_visible(p.Handle, p.Base, unsafe.Pointer(plot), 0, &visible, &failure) == 0 {
		return false, errors.New(C.GoString(&failure.text[0]))
	}
	if err := check(); err != nil {
		return false, err
	}
	return visible != 0, nil
}

func (h *services) posePlotParent(p gamecore.Provider, b *entityBinding, actors, base func(float32) error) error {
	if b != nil && b.plotFailure != nil {
		return b.plotFailure
	}
	if b != nil && b.plotPoseActive {
		return b.requirePlotContinuation()
	}
	if h == nil {
		return errors.New("Parent POSE has no actual graphics Host")
	}
	return b.advancePlotParentPose(h.plotAnimationDisabled, plotParentPoseCalls{
		activeVisible: func(plot uintptr) (bool, error) { return h.plotParentActiveVisible(p, b, plot) },
		actors:        actors,
		base:          base,
	})
}
