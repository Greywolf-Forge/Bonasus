//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "private_image_native.h"
*/
import "C"

import (
	"errors"
	"image"
	"unsafe"
)

type privateImageGroupState struct {
	image, target, camera, scenario, window uint64
	width, height                           uint32
	ready, unorm8, selected                 bool
	normalMode                              int64
	frame                                   privateSceneNativeFrame
}

func (w *Window) privateImageNPOTLimit() (uint32, error) {
	var limit C.uint32_t
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() { ok = C.x5_private_image_npot_limit_v1(w.native, &limit, &failure) })
	return uint32(limit), privateSceneNativeResult(ok, &failure, unwind)
}

func (w *Window) privateImageNativeFormat() (int32, error) {
	var format C.int32_t
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() { ok = C.x5_private_image_format_v1(w.native, &format, &failure) })
	return int32(format), privateSceneNativeResult(ok, &failure, unwind)
}
func (w *Window) privateImageNativeCreate(width, height uint32, format int32) (*C.x5_texture, error) {
	var out *C.x5_texture
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_texture_create_empty(w.native, C.uint32_t(width), C.uint32_t(height), C.int32_t(format), 1, &out, &failure)
	})
	return out, privateSceneNativeResult(ok, &failure, unwind)
}
func (w *Window) privateImageGroupCreate(image *C.x5_texture) (uint64, error) {
	var out C.uint64_t
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() { ok = C.x5_private_image_group_create_v1(w.native, image, &out, &failure) })
	return uint64(out), privateSceneNativeResult(ok, &failure, unwind)
}
func (w *Window) privateImageGroupObserve(group uint64) (privateImageGroupState, error) {
	var out C.x5_private_image_group_state_v1
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() { ok = C.x5_private_image_group_observe_v1(w.native, C.uint64_t(group), &out, &failure) })
	state := privateImageGroupState{image: uint64(out.image), target: uint64(out.render_target),
		camera: uint64(out.camera), scenario: uint64(out.scenario), window: uint64(out.window_viewport),
		width: uint32(out.width), height: uint32(out.height), ready: out.ready != 0, unorm8: out.unorm8 != 0,
		frame: privateSceneNativeFrameValue(out.frame), selected: out.selected != 0, normalMode: int64(out.normal_mode)}
	return state, privateSceneNativeResult(ok, &failure, unwind)
}
func (w *Window) privateImageGroupDraw(group uint64, clear [4]float32) (privateSceneNativeFrame, error) {
	var out C.x5_private_scene_frame_v1
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_private_image_group_draw_v1(w.native, C.uint64_t(group), (*C.float)(unsafe.Pointer(&clear[0])), &out, &failure)
	})
	return privateSceneNativeFrameValue(out), privateSceneNativeResult(ok, &failure, unwind)
}
func (w *Window) privateImageGroupFree(group uint64) (bool, error) {
	var released C.int
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() { ok = C.x5_private_image_group_free_v1(w.native, C.uint64_t(group), &released, &failure) })
	return released != 0, privateSceneNativeResult(ok, &failure, unwind)
}
func (w *Window) privateImageGroupTarget(group uint64, target nodeRef) error {
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_private_image_group_target_v1(w.native, C.uint64_t(group), unsafe.Pointer(target), &failure)
	})
	return privateSceneNativeResult(ok, &failure, unwind)
}

func (w *Window) privateImageGroupScope(group uint64, begin bool, clear [4]float32) (bool, error) {
	var accepted C.int
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_private_image_group_scope_v1(w.native, C.uint64_t(group), privateSceneNativeBool(begin),
			(*C.float)(unsafe.Pointer(&clear[0])), &accepted, &failure)
	})
	return accepted != 0, privateSceneNativeResult(ok, &failure, unwind)
}

func (w *Window) privateImageGroupBeginColor(held *privateSceneTarget, packed uint32) (privateImageColorPrefix, error) {
	var out C.x5_private_image_color_prefix_v1
	var failure C.x5_win_error
	var ok C.int
	g := held.imageGroup
	unwind := w.withNativeCall(func() {
		ok = C.x5_private_image_group_begin_color_v1(w.native, unsafe.Pointer(held.port),
			C.uint64_t(g.native), g.image.native, C.uint32_t(packed), &out, &failure)
	})
	prefix := privateImageColorPrefix{beginCalled: out.begin_called != 0,
		bindingKnown: out.binding_known != 0, bindingAcquired: out.binding_acquired != 0,
		clearKnown: out.color_known != 0, clearCalled: out.color_clear_called != 0, clearResult: out.color_clear_result != 0}
	return prefix, privateSceneNativeResult(ok, &failure, unwind)
}

func (w *Window) readRenderedImagePixels(r *residentRenderedImage) (viewportReadbackPixels, error) {
	if err := w.check(); err != nil {
		return viewportReadbackPixels{}, err
	}
	if r == nil || r.pool == nil || r.pool.w != w || !r.ShaderTextureObjectReady() {
		return viewportReadbackPixels{}, errors.New("rendered readback requires its retained physical image")
	}
	size := image.Pt(int(r.width), int(r.height))
	if !validViewportReadbackExtent(size) {
		return viewportReadbackPixels{}, errors.New("invalid rendered image extent")
	}
	pixels := viewportReadbackPixels{size: size, format: viewportImageRGBA8, data: make([]byte, size.X*size.Y*4)}
	var format C.int32_t
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_private_image_pixels_v1(w.native, r.native, C.uint32_t(r.width), C.uint32_t(r.height),
			(*C.uint8_t)(unsafe.Pointer(&pixels.data[0])), C.size_t(len(pixels.data)), &format, &failure)
	})
	pixels.sourceFormat = int(format)
	return pixels, privateSceneNativeResult(ok, &failure, unwind)
}

func (w *Window) validatePrivateImageGroupTarget(group uint64, target nodeRef) error {
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_private_image_group_target_validate_v1(w.native, C.uint64_t(group), unsafe.Pointer(target), &failure)
	})
	return privateSceneNativeResult(ok, &failure, unwind)
}
