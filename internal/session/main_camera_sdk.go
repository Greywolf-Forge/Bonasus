//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "main_camera_sdk.h"
*/
import "C"

import (
	"errors"

	"bonasusx5/internal/gamecore"
)

type mainCameraScalar uint32

const (
	mainCameraStartDistance   mainCameraScalar = C.X5_MAIN_CAMERA_START_DISTANCE
	mainCameraMinimumDistance mainCameraScalar = C.X5_MAIN_CAMERA_MIN_DISTANCE
	mainCameraMaximumTurn     mainCameraScalar = C.X5_MAIN_CAMERA_MAX_TURN_OFFSET
	mainCameraSpecialPitch    mainCameraScalar = C.X5_MAIN_CAMERA_SPECIAL_PITCH
	mainCameraUpperPitch      mainCameraScalar = C.X5_MAIN_CAMERA_UPPER_PITCH
	mainCameraLowerPitch      mainCameraScalar = C.X5_MAIN_CAMERA_LOWER_PITCH
	mainCameraMaximumYaw      mainCameraScalar = C.X5_MAIN_CAMERA_MAX_YAW
	mainCameraMinimumYaw      mainCameraScalar = C.X5_MAIN_CAMERA_MIN_YAW
	mainCameraFieldOfView     mainCameraScalar = C.X5_MAIN_CAMERA_FIELD_OF_VIEW
	mainCameraFarClipHeight   mainCameraScalar = C.X5_MAIN_CAMERA_FAR_CLIP_Z_HEIGHT
	mainCameraMaximumTravel   mainCameraScalar = C.X5_MAIN_CAMERA_MAX_TRAVEL_DISTANCE
)

func readMainCameraScalar(p gamecore.Provider, kind mainCameraScalar) (float32, error) {
	var value C.float
	var failure C.x5_failure
	if C.x5_main_camera_scalar(p.Handle, p.Base, C.uint32_t(kind), &value, &failure) == 0 {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}
	return float32(value), Check(p)
}
