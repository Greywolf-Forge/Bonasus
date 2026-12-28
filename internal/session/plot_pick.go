//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "ground_input.h"
*/
import "C"

import (
	"unsafe"

	"bonasusx5/internal/gamecore"
)

const pythonPickMode = 17

func activePlotRevealed(p gamecore.Provider, plot unsafe.Pointer) (bool, error) {
	var visible C.int
	var f C.x5_failure
	rc := C.x5_active_plot_revealed_v1(p.Handle, p.Base, plot, &visible, &f)
	return visible != 0, nativePointerResult(p, rc, &f)
}

func (h *services) pickScriptPlot(p gamecore.Provider, plot unsafe.Pointer) error {
	if err := h.setMode(p, 0); err != nil {
		return err
	}
	if visible, err := activePlotRevealed(p, plot); err != nil || !visible {
		return err
	}
	var approved C.int32_t
	var f C.x5_failure
	rc := C.x5_can_pick_plot_v1(p.Handle, p.Base, plot, &approved, &f)
	if err := nativePointerResult(p, rc, &f); err != nil {
		return err
	}
	if approved != 0 {
		rc = C.x5_report_picked_plot_v1(p.Handle, p.Base, plot, &f)
		if err := nativePointerResult(p, rc, &f); err != nil {
			return err
		}
	}
	return h.finishInput(p)
}
