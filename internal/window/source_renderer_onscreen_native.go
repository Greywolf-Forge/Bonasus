//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "source_renderer_onscreen_native.h"
*/
import "C"

import (
	"errors"
	"math"
)

type sourceOnscreenNativeLease struct {
	window *Window
	native *C.x5_source_onscreen_lease
}

func sourceOnscreenColorValue(v C.x5_source_onscreen_color_v1) (sourceOnscreenColorState, error) {
	if v.width <= 0 || v.height <= 0 || uint64(v.width) > math.MaxUint32 || uint64(v.height) > math.MaxUint32 {
		return sourceOnscreenColorState{}, errors.New("actual onscreen texture has no representable DWORD extent")
	}
	return sourceOnscreenColorState{
		rootObject: uint64(v.root_object), viewport: uint64(v.viewport),
		textureObject: uint64(v.texture_object), texture: uint64(v.texture),
		width: uint32(v.width), height: uint32(v.height), backend: int32(v.backend),
	}, nil
}

func (w *Window) acquireSourceOnscreenColor() (sourceOnscreenColorLease, sourceOnscreenColorState, error) {
	if err := w.check(); err != nil {
		return nil, sourceOnscreenColorState{}, err
	}
	var native *C.x5_source_onscreen_lease
	var out C.x5_source_onscreen_color_v1
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_source_onscreen_color_v1_acquire(w.native, &native, &out, &failure)
	})
	err := privateSceneNativeResult(ok, &failure, unwind)
	if native == nil {
		return nil, sourceOnscreenColorState{}, errors.Join(err, errors.New("actual onscreen lease was not acquired"))
	}
	state, valueErr := sourceOnscreenColorValue(out)
	return &sourceOnscreenNativeLease{window: w, native: native}, state, errors.Join(err, valueErr)
}

func (n *sourceOnscreenNativeLease) checkSourceOnscreenColor() error {
	if n == nil || n.window == nil {
		return errors.New("onscreen native lease has no Window owner")
	}
	return n.window.check()
}
func (n *sourceOnscreenNativeLease) observeSourceOnscreenColor() (sourceOnscreenColorState, error) {
	if err := n.checkSourceOnscreenColor(); err != nil {
		return sourceOnscreenColorState{}, err
	}
	if n.native == nil {
		return sourceOnscreenColorState{}, errors.New("onscreen native texture lease is retired")
	}
	var out C.x5_source_onscreen_color_v1
	var failure C.x5_win_error
	var ok C.int
	unwind := n.window.withNativeCall(func() {
		ok = C.x5_source_onscreen_color_v1_observe(n.window.native, n.native, &out, &failure)
	})
	if err := privateSceneNativeResult(ok, &failure, unwind); err != nil {
		return sourceOnscreenColorState{}, err
	}
	return sourceOnscreenColorValue(out)
}
func (n *sourceOnscreenNativeLease) releaseSourceOnscreenColor() error {
	if n != nil && n.native == nil {
		return nil
	}
	if err := n.checkSourceOnscreenColor(); err != nil {
		return &privateImageError{err, n.releaseSourceOnscreenColor}
	}
	var failure C.x5_win_error
	var ok C.int
	unwind := n.window.withNativeCall(func() {
		ok = C.x5_source_onscreen_color_v1_release(n.window.native, n.native, &failure)
		if ok != 0 {
			n.native = nil
		}
	})
	if err := privateSceneNativeResult(ok, &failure, unwind); err != nil {
		return &privateImageError{err, n.releaseSourceOnscreenColor}
	}
	return nil
}

var _ sourceOnscreenColorLease = (*sourceOnscreenNativeLease)(nil)
