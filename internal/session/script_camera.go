//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"fmt"
	"math"

	"bonasusx5/internal/gamecore"
)

func (h *services) scriptCamera(p gamecore.Provider, name string, bits int32) (value, live int32, err error) {
	control := h.mainCamera
	if control == nil {
		return 0, 0, nil
	}
	turn, pitch := control.MainCameraAngles()
	switch name {
	case "cameraBaseTurn":
		return int32(math.Float32bits(turn)), 1, nil
	case "cameraBasePitch":
		return int32(math.Float32bits(pitch)), 1, nil
	}
	amount := math.Float32frombits(uint32(bits))
	switch name {
	case "cameraSetBaseTurn":
		err = control.SetMainCameraBaseTurn(amount)
	case "cameraSetBasePitch":
		err = control.SetMainCameraBasePitch(amount)
	case "cameraTurnLeft", "cameraTurnRight":
		err = control.TurnMainCamera(name == "cameraTurnLeft", amount)
	case "cameraZoomIn", "cameraZoomOut":
		_, err = h.changeMainCameraZoom(p, amount, name == "cameraZoomOut")
	default:
		err = fmt.Errorf("unknown camera request %q", name)
	}
	return 0, 1, err
}
