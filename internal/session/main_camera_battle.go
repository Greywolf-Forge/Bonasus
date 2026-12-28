//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "camera.h"
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
)

func readBattleCameraDirection(borrow unsafe.Pointer) ([3]float32, error) {
	var value C.x5_camera_direction
	if C.x5_camera_direction_fields_v1(borrow, &value) == 0 {
		return [3]float32{}, errors.New("battle direction is missing")
	}
	return [3]float32{float32(value.x), float32(value.y), float32(value.z)}, nil
}

func cameraNumDirections(p gamecore.Provider) (int32, error) {
	var value C.int
	var diag C.x5_failure
	if C.x5_camera_num_directions_v1(p.Handle, p.Base, &value, &diag) == 0 {
		return 0, errors.New(C.GoString(&diag.text[0]))
	}
	return int32(value), Check(p)
}
