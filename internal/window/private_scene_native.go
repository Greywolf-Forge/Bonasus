//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "private_scene_native.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

const (
	privateSceneRawFrameNone int64 = iota
	privateSceneRawFramePending
	privateSceneRawFrameSubmitted
	privateSceneRawFrameRefused
)
const (
	privateSceneRawReasonNone int64 = iota
	privateSceneRawReasonReconfigured
	privateSceneRawReasonDisabled
	privateSceneRawReasonViewportProfile
)

type privateSceneNativeFrame struct {
	Epoch, EngineFrame, Status, Reason         int64
	RawSceneClearSubmitted, ScenePathCompleted bool
}

func privateSceneNativeResult(ok C.int, failure *C.x5_win_error, unwind error) error {
	var err error
	if ok == 0 {
		err = errors.New(C.GoString(&failure.text[0]))
	}
	return errors.Join(err, unwind)
}

func privateSceneNativeBool(value bool) C.int {
	if value {
		return 1
	}
	return 0
}

func privateSceneNativeFrameValue(out C.x5_private_scene_frame_v1) privateSceneNativeFrame {
	return privateSceneNativeFrame{
		Epoch: int64(out.epoch), EngineFrame: int64(out.engine_frame),
		Status: int64(out.status), Reason: int64(out.reason),
		RawSceneClearSubmitted: out.raw_scene_clear_submitted != 0,
		ScenePathCompleted:     out.scene_path_completed != 0,
	}
}

func (w *Window) privateSceneNativeCameraCreate(port nodeRef) (uint64, error) {
	if err := w.check(); err != nil {
		return 0, err
	}
	var camera C.uint64_t
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_private_scene_camera_create_v1(w.native, unsafe.Pointer(port), &camera, &failure)
	})
	return uint64(camera), privateSceneNativeResult(ok, &failure, unwind)
}

func (w *Window) privateSceneNativeCameraSet(camera uint64, enabled bool, view [12]float32,
	projection [16]float32, ortho bool, viewport [4]int32) (bool, error) {
	if err := w.check(); err != nil {
		return false, err
	}
	var accepted C.int
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_private_scene_camera_set_v1(w.native, C.uint64_t(camera), privateSceneNativeBool(enabled),
			(*C.float)(unsafe.Pointer(&view[0])), (*C.float)(unsafe.Pointer(&projection[0])),
			privateSceneNativeBool(ortho), (*C.int32_t)(unsafe.Pointer(&viewport[0])), &accepted, &failure)
	})
	return accepted != 0, privateSceneNativeResult(ok, &failure, unwind)
}

func (w *Window) privateSceneNativeCameraFree(port nodeRef, camera uint64) (released bool, err error) {
	if err = w.check(); err != nil {
		return false, err
	}
	var freed C.int
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_private_scene_camera_free_v1(w.native, unsafe.Pointer(port), C.uint64_t(camera), &freed, &failure)
	})
	return freed != 0, privateSceneNativeResult(ok, &failure, unwind)
}

func (w *Window) privateSceneNativeRawClear(port nodeRef, enabled bool, color rgba) error {
	if err := w.check(); err != nil {
		return err
	}
	channels := [4]float32{color.R, color.G, color.B, color.A}
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_private_scene_raw_clear_v1(w.native, unsafe.Pointer(port), privateSceneNativeBool(enabled),
			(*C.float)(unsafe.Pointer(&channels[0])), &failure)
	})
	return privateSceneNativeResult(ok, &failure, unwind)
}

func (w *Window) privateSceneNativeRawClearState(port nodeRef) (bool, rgba, error) {
	if err := w.check(); err != nil {
		return false, rgba{}, err
	}
	var enabled C.int
	var channels [4]C.float
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_private_scene_raw_clear_state_v1(w.native, unsafe.Pointer(port), &enabled, &channels[0], &failure)
	})
	color := rgba{float32(channels[0]), float32(channels[1]), float32(channels[2]), float32(channels[3])}
	return enabled != 0, color, privateSceneNativeResult(ok, &failure, unwind)
}

func (w *Window) privateSceneNativeObserve(port nodeRef) (privateSceneNativeFrame, error) {
	if err := w.check(); err != nil {
		return privateSceneNativeFrame{}, err
	}
	var out C.x5_private_scene_frame_v1
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_private_scene_observe_v1(w.native, unsafe.Pointer(port), &out, &failure)
	})
	return privateSceneNativeFrameValue(out), privateSceneNativeResult(ok, &failure, unwind)
}

func (w *Window) privateSceneNativeDraw(port nodeRef) (privateSceneNativeFrame, error) {
	if err := w.check(); err != nil {
		return privateSceneNativeFrame{}, err
	}
	var out C.x5_private_scene_frame_v1
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_private_scene_draw_v1(w.native, unsafe.Pointer(port), &out, &failure)
	})
	return privateSceneNativeFrameValue(out), privateSceneNativeResult(ok, &failure, unwind)
}

func (w *Window) privateSceneNativeDisable2D(port nodeRef, disabled bool) error {
	if err := w.check(); err != nil {
		return err
	}
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_private_scene_disable_2d_v1(w.native, unsafe.Pointer(port), privateSceneNativeBool(disabled), &failure)
	})
	return privateSceneNativeResult(ok, &failure, unwind)
}

func (w *Window) privateSceneNativeSize(port nodeRef, width, height int32) error {
	if err := w.check(); err != nil {
		return err
	}
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_private_scene_size_v1(w.native, unsafe.Pointer(port), C.int32_t(width), C.int32_t(height), &failure)
	})
	return privateSceneNativeResult(ok, &failure, unwind)
}
