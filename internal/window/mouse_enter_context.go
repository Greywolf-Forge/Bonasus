//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "mouse_enter_context.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

type nativeMouseEnterContext struct {
	Receiver        uint64
	Viewport, Local vec2
	Available       bool
	Origin          string
}

func (w *Window) controlEnterContext(control nodeRef, id uint64) (nativeMouseEnterContext, error) {
	var out C.x5_mouse_enter_context
	var failure C.x5_win_error
	var ok C.int
	err := w.withNativeCall(func() {
		ok = C.x5_control_enter_context(w.native, unsafe.Pointer(control), C.uint64_t(id), &out, &failure)
	})
	if ok == 0 {
		err = errors.Join(err, errors.New(C.GoString(&failure.text[0])))
	}
	if err != nil {
		return nativeMouseEnterContext{}, err
	}
	result := nativeMouseEnterContext{
		Receiver: uint64(out.receiver_id), Available: out.available != 0,
		Viewport: vec2{float32(out.viewport[0]), float32(out.viewport[1])},
		Local:    vec2{float32(out.local[0]), float32(out.local[1])},
	}
	switch out.origin {
	case 1:
		result.Origin = "hover"
	case 2:
		result.Origin = "hierarchy"
	}
	return result, nil
}
