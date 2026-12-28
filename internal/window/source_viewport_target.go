//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "source_draw_native.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

type sourceViewportTarget struct {
	window   SourceWindowRID
	viewport SourceViewportRID
	target   SourceRenderTargetRID
}

func (v sourceViewportTarget) child() bool {
	return v.window != 0 && v.viewport != 0 && v.target != 0 && uint64(v.window) != uint64(v.viewport)
}

func (v sourceViewportTarget) matches(s SourceNormalSampleDependency) bool {
	return v.child() && s.WindowViewport == v.window && s.ConsumerViewport == v.viewport && s.ConsumerRenderTarget == v.target
}

func (w *Window) sourceViewportTarget(viewport nodeRef) (SourceViewportRID, SourceRenderTargetRID, error) {
	if w == nil || viewport == nil {
		return 0, 0, errors.New("missing source viewport")
	}
	if err := w.check(); err != nil {
		return 0, 0, err
	}
	var port, target C.uint64_t
	var failure C.x5_win_error
	if C.x5_source_viewport_target_v1(w.native, unsafe.Pointer(viewport), &port, &target, &failure) == 0 {
		return 0, 0, errors.New(C.GoString(&failure.text[0]))
	}
	if port == 0 || target == 0 {
		return 0, 0, errors.New("source viewport has no active render target")
	}
	return SourceViewportRID(port), SourceRenderTargetRID(target), nil
}
