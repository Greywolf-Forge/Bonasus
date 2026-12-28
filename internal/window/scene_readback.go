//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "scene.h"
#include "texture.h"
#include <stdlib.h>
*/
import "C"

import (
	"fmt"
	"unsafe"
)

func (w *Window) shaderParameterFloat(material nodeRef, name string) (float64, error) {
	if err := w.check(); err != nil {
		return 0, err
	}
	key := C.CString(name)
	defer C.free(unsafe.Pointer(key))
	var value C.double
	var failure C.x5_win_error
	if C.x5_scene_shader_real(w.native, unsafe.Pointer(material), key, C.size_t(len(name)), &value, &failure) == 0 {
		return 0, fmt.Errorf("read shader parameter %s: %s", name, C.GoString(&failure.text[0]))
	}
	return float64(value), nil
}

func (w *Window) shaderParameterObjectID(material nodeRef, name string) (uint64, error) {
	if err := w.check(); err != nil {
		return 0, err
	}
	key := C.CString(name)
	defer C.free(unsafe.Pointer(key))
	var identity C.uint64_t
	var failure C.x5_win_error
	if C.x5_scene_shader_object_id(w.native, unsafe.Pointer(material), key, C.size_t(len(name)), &identity, &failure) == 0 {
		return 0, fmt.Errorf("read shader object parameter %s: %s", name, C.GoString(&failure.text[0]))
	}
	return uint64(identity), nil
}

func (w *Window) textureObjectID(texture *C.x5_texture) (uint64, error) {
	if err := w.check(); err != nil {
		return 0, err
	}
	var identity C.uint64_t
	var failure C.x5_win_error
	if C.x5_texture_object_id(w.native, texture, &identity, &failure) == 0 {
		return 0, fmt.Errorf("read native texture identity: %s", C.GoString(&failure.text[0]))
	}
	return uint64(identity), nil
}

func (w *Window) meshActiveMaterialObjectID(instance nodeRef, surface int) (uint64, error) {
	if err := w.check(); err != nil {
		return 0, err
	}
	var identity C.uint64_t
	var failure C.x5_win_error
	if C.x5_scene_active_material_id(w.native, unsafe.Pointer(instance), C.int64_t(surface), &identity, &failure) == 0 {
		return 0, fmt.Errorf("read active surface material: %s", C.GoString(&failure.text[0]))
	}
	return uint64(identity), nil
}

func (w *Window) cameraProjectPoint(camera nodeRef, point vec3) (vec2, error) {
	if err := w.check(); err != nil {
		return vec2{}, err
	}
	input := [3]C.float{C.float(point.X), C.float(point.Y), C.float(point.Z)}
	var value [2]C.float
	var failure C.x5_win_error
	if C.x5_scene_camera_project(w.native, unsafe.Pointer(camera), &input[0], &value[0], &failure) == 0 {
		return vec2{}, fmt.Errorf("read native camera projection: %s", C.GoString(&failure.text[0]))
	}
	return vec2{float32(value[0]), float32(value[1])}, nil
}

func (s *scene) real(node nodeRef, getter string) (out float64) {
	key := C.CString(getter)
	defer C.free(unsafe.Pointer(key))
	var value C.double
	s.guardedNativeCall(func() error {
		var failure C.x5_win_error
		if C.x5_scene_real(s.w.native, unsafe.Pointer(node), key, &value, &failure) == 0 {
			return fmt.Errorf("read native %s: %s", getter, C.GoString(&failure.text[0]))
		}
		return nil
	})
	return float64(value)
}

func (s *scene) vector2(node nodeRef, getter string) vec2 {
	key := C.CString(getter)
	defer C.free(unsafe.Pointer(key))
	var value [2]C.float
	s.guardedNativeCall(func() error {
		var failure C.x5_win_error
		if C.x5_scene_vec2(s.w.native, unsafe.Pointer(node), key, &value[0], &failure) == 0 {
			return fmt.Errorf("read native %s: %s", getter, C.GoString(&failure.text[0]))
		}
		return nil
	})
	return vec2{float32(value[0]), float32(value[1])}
}
