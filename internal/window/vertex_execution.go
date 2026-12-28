//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "vertex_execution.h"
*/
import "C"

import (
	"fmt"

	"bonasusx5/internal/nap"
)

type VertexExecutionMode uint32

const (
	VertexProgrammableOnly   VertexExecutionMode = C.X5_VERTEX_PROGRAMMABLE_ONLY
	VertexSoftwareProcessing VertexExecutionMode = C.X5_VERTEX_SOFTWARE_PROCESSING
	VertexFixedFunction      VertexExecutionMode = C.X5_VERTEX_FIXED_FUNCTION
)

type VertexExecutionState struct {
	Backend RendererBackend
	Mode    VertexExecutionMode
}

type VertexInputLimits struct {
	Backend                            RendererBackend
	MaximumBindings, MaximumAttributes uint32
}

func vertexExecutionFailure(failure *C.x5_win_error) error {
	return &nap.UnsupportedCurrent{Operation: C.GoString(&failure.text[0])}
}

func (w *Window) VertexExecutionState() (VertexExecutionState, error) {
	if err := w.check(); err != nil {
		return VertexExecutionState{}, err
	}
	if w.rendererHeld && w.heldExecution != (VertexExecutionState{}) {
		return w.heldExecution, nil
	}
	var out C.x5_vertex_execution
	var failure C.x5_win_error
	if C.x5_window_vertex_execution_v1(w.native, &out, &failure) == 0 {
		return VertexExecutionState{}, vertexExecutionFailure(&failure)
	}
	state := VertexExecutionState{RendererBackend(out.backend), VertexExecutionMode(out.mode)}
	if (state.Backend != RendererCompatibility && state.Backend != RendererForwardPlus) || state.Mode != VertexProgrammableOnly {
		return VertexExecutionState{}, &nap.UnsupportedCurrent{Operation: fmt.Sprintf("unknown active vertex execution %+v", state)}
	}
	if w.rendererHeld {
		w.heldExecution = state
	}
	return state, nil
}

func (w *Window) RequireVertexExecution(mode VertexExecutionMode) error {
	if err := w.check(); err != nil {
		return err
	}
	upload := w.borrowSceneCall("", 0)
	defer w.releaseSceneCall(upload)
	if C.x5_window_require_vertex_execution_v1(w.native, C.uint32_t(mode), &upload.failure) == 0 {
		return vertexExecutionFailure(&upload.failure)
	}
	return nil
}

func (w *Window) VertexInputLimits() (VertexInputLimits, error) {
	if err := w.check(); err != nil {
		return VertexInputLimits{}, err
	}
	var out C.x5_vertex_input_limits
	var failure C.x5_win_error
	if C.x5_window_vertex_input_limits_v1(w.native, &out, &failure) == 0 {
		return VertexInputLimits{}, vertexExecutionFailure(&failure)
	}
	return VertexInputLimits{RendererBackend(out.backend), uint32(out.maximum_bindings), uint32(out.maximum_attributes)}, nil
}

func (p *GeometryResidency) CurrentSkinCapabilities() (nap.SkinRendererCapabilities, error) {
	if err := p.check(); err != nil {
		return nap.SkinRendererCapabilities{}, err
	}
	state, err := p.w.VertexExecutionState()
	if err != nil {
		return nap.SkinRendererCapabilities{}, err
	}
	if state.Mode != VertexProgrammableOnly {
		return nap.SkinRendererCapabilities{}, &nap.UnsupportedCurrent{Operation: "Skin renderer execution mode is unavailable"}
	}
	return nap.SkinRendererCapabilities{VertexShaderAvailable: true}, nil
}

func (p *GeometryResidency) ShaderFactoryState() (nap.CurrentShaderFactoryState, error) {
	if err := p.check(); err != nil {
		return nap.CurrentShaderFactoryState{}, err
	}
	state, err := p.w.VertexExecutionState()
	if err != nil {
		return nap.CurrentShaderFactoryState{}, err
	}
	if state.Mode != VertexProgrammableOnly {
		return nap.CurrentShaderFactoryState{}, &nap.UnsupportedCurrent{Operation: "factory renderer execution mode is unavailable"}
	}
	return nap.CurrentShaderFactoryState{}, nil
}

func (p *GeometryResidency) SetShaderSoftwareVertexProcessing(value bool) error {
	if err := p.check(); err != nil {
		return err
	}
	mode := VertexProgrammableOnly
	if value {
		mode = VertexSoftwareProcessing
	}
	return p.w.RequireVertexExecution(mode)
}
