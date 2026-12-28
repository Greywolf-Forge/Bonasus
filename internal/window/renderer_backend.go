//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "window.h"
*/
import "C"

import "errors"

type RendererBackend int32

const (
	RendererCompatibility RendererBackend = C.X5_RENDERER_COMPATIBILITY
	RendererForwardPlus   RendererBackend = C.X5_RENDERER_FORWARD_PLUS
)

type RendererIdentity struct {
	Backend                 RendererBackend
	Method, Driver, Adapter string
}

func (actual RendererIdentity) WorldSourceDisplayTypedADD() (bool, error) {
	switch {
	case actual.Backend == RendererCompatibility && actual.Method == "gl_compatibility" && actual.Driver == "opengl3":
		return false, nil
	case actual.Backend == RendererForwardPlus && actual.Method == "forward_plus" && actual.Driver == "vulkan":
		return true, nil
	default:
		return false, errors.New("WORLD source display requires a complete supported renderer identity")
	}
}

func (w *Window) RendererIdentity() (RendererIdentity, error) {
	access, err := w.drawAccess()
	if err != nil {
		return RendererIdentity{}, err
	}
	return access.rendererIdentity()
}

type drawAccess struct{ window *Window }

func (w *Window) drawAccess() (drawAccess, error) {
	if err := w.check(); err != nil {
		return drawAccess{}, err
	}
	return drawAccess{w}, nil
}

func (a drawAccess) rendererIdentity() (RendererIdentity, error) {
	w := a.window

	if (w.drawRunning || w.rendererHeld) && w.drawRenderer.Method != "" {
		return w.drawRenderer, nil
	}
	var out C.x5_renderer_identity
	var failure C.x5_win_error
	if C.x5_window_renderer_identity_v1(w.native, &out, &failure) == 0 {
		return RendererIdentity{}, errors.New(C.GoString(&failure.text[0]))
	}
	actual := RendererIdentity{Backend: RendererBackend(out.backend), Method: C.GoString(&out.method[0]), Driver: C.GoString(&out.driver[0]), Adapter: C.GoString(&out.adapter[0])}
	if w.drawRunning || w.rendererHeld {
		w.drawRenderer = actual
	}
	return actual, nil
}

func (w *Window) holdRenderer() (release func()) {
	if w.drawRunning || w.rendererHeld {
		return func() {}
	}
	w.rendererHeld = true
	return func() {
		w.rendererHeld = false
		w.heldExecution = VertexExecutionState{}
		w.drawRenderer = RendererIdentity{}
		w.drawLimits = nil
	}
}

func (w *Window) finishDrawCallback() {
	w.drawRenderer = RendererIdentity{}
	w.drawLimits = nil
	w.drawRunning = false
}
