//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "camera.h"
#include "persistence.h"
*/
import "C"
import "errors"

//export x5_camera_control_v1
func x5_camera_control_v1(token C.uintptr_t, op, value C.int) C.int {
	h := mapOwner(token)
	if h == nil {
		return -1
	}
	if h.mainCamera == nil {
		if op == C.X5_CAM_SATELLITE || op == C.X5_CAM_MOUSE_FLY || op == C.X5_CAM_CYCLE_FLY {
			return 0
		}
		return -1
	}
	z := h.mainCamera
	var state func() bool
	switch op {
	case C.X5_CAM_ORTHO:
		state = z.MainCameraOrtho
	case C.X5_CAM_SATELLITE:
		state = z.MainCameraSatellite
	case C.X5_CAM_MOUSE_FLY:
		state = z.MainCameraMouseFlying
	case C.X5_CAM_FLY, C.X5_CAM_CYCLE_FLY:
		state = z.MainCameraFlying
	default:
		return -1
	}
	on := value != 0
	cycle := op == C.X5_CAM_CYCLE_FLY
	if cycle {
		if value%2 == 0 {
			return 0
		}
		on = !state()
	}
	if (cycle || value >= 0) && on != state() {
		err := func() error {
			if op == C.X5_CAM_MOUSE_FLY {
				z.SetMainCameraMouseFlying(on)
				return h.cameraNotice("Camera mouse", on)
			}
			startup, err := h.mainCameraInterpolationCalls(activeClient.Load().provider, z)
			if err != nil {
				return err
			}
			switch op {
			case C.X5_CAM_SATELLITE:
				return z.SetMainCameraSatellite(on, startup, func(enabled bool) error { return h.cameraNotice("Satellite camera", enabled) })
			case C.X5_CAM_ORTHO:
				return z.SetMainCameraOrtho(on, startup)
			}
			if on {
				allow, err := h.mainCameraConfiguration("AllowFlying", "Allow Camera Flying")
				if err != nil || allow == 0 {
					return err
				}
				if h.navigationBlocked(h.cityScreen, h.hasOpenForm()) {
					return nil
				}
			}
			if cycle {
				err = z.CycleMainCameraFlying(int(value), startup)
			} else {
				err = z.SetMainCameraFlying(on, startup)
			}
			if err != nil || state() != on {
				return err
			}
			return h.cameraNotice("Camera flying", on)
		}()
		if err != nil {
			h.fail(err)
			return -1
		}
	}
	if state() {
		return 1
	}
	return 0
}

//export x5_camera_turn_v1
func x5_camera_turn_v1(token C.uintptr_t, left C.int, increment C.float) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	if h.mainCamera != nil {
		if err := h.mainCamera.TurnMainCamera(left != 0, float32(increment)); err != nil {
			h.fail(err)
			return 0
		}
	}
	return 1
}

func (h *services) cameraNotice(label string, on bool) error {
	p := activeClient.Load().provider
	seat, err := playerTurnIdentity(p, -1)
	if err != nil {
		return err
	}
	if seat.Player < 0 {
		return nil
	}
	var duration C.int32_t
	var failure C.x5_failure
	if C.x5_message_time_v1(p.Handle, p.Base, &duration, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	text := label + " disabled."
	if on {
		text = label + " enabled."
	}
	return h.publishHUD(HUDMessage{Player: seat.Player, Turn: seat.Turn, Length: int(duration), Force: true, Type: 1, Color: -1, X: -1, Y: -1, Text: text})
}
