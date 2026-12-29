// SPDX-License-Identifier: MIT
package presentation

import (
	"math"

	"bonasusx5/internal/pc24"
)

func (z *OrdinaryZoom) desiredDirection(maximum, minimum func() (float32, error), count func() (int32, error)) (int32, error) {
	yaw, err := cameraSourceYaw(z.desired.SmoothTurn, maximum, minimum)
	if err != nil {
		return 0, err
	}
	angle := float32(pc24.Add(float64(z.desired.BaseTurn), yaw))
	return cameraSourceDirection(angle, count)
}

func (z *OrdinaryZoom) CameraRelativeDirection(direction int32, startup MainCameraStartupCalls, count func() (int32, error)) (int32, error) {
	m, err := z.mainCameraLive()
	if err != nil {
		return 0, err
	}
	if !m.sourceBirth || !m.initialized {
		return 0, mainCameraUnsupported("keypad direction requires an initialized camera")
	}
	view, err := z.desiredDirection(startup.MaximumYaw, startup.MinimumYaw, count)
	if err != nil {
		return 0, err
	}
	n, err := count()
	if err != nil {
		return 0, err
	}
	if direction < 0 || n <= 0 {
		return 0, mainCameraUnsupported("invalid keypad direction or SDK direction count")
	}
	return int32((int64(direction) + int64(view)) % int64(n)), nil
}

func cameraSourceDirection(angle float32, readCount func() (int32, error)) (int32, error) {
	quotient := pc24.Mul(float64(angle), float64(math.Float32frombits(0x3cb60b61)))
	if math.IsNaN(quotient) || math.IsInf(quotient, 0) {
		return 0, mainCameraUnsupported("battle camera: direction quotient must be finite")
	}
	integer, fraction := math.Modf(quotient)
	if fraction < -.5 {
		integer = pc24.Sub(integer, 1)
	} else if fraction > .5 {
		integer = pc24.Add(integer, 1)
	}
	if integer < -0x1p63 || integer >= 0x1p63 {
		return 0, mainCameraUnsupported("battle camera: direction exceeds signed 64-bit range")
	}
	value := -int32(uint32(int64(integer)))
	read := func() (int32, error) {
		if readCount == nil {
			return 0, mainCameraUnsupported("battle camera: direction count callback is missing")
		}
		count, err := readCount()
		if err != nil {
			return count, err
		}
		if count <= 0 {
			return 0, mainCameraUnsupported("battle camera: SDK direction count must be positive")
		}
		return count, nil
	}
	for value < 0 {
		count, err := read()
		if err != nil {
			return 0, err
		}
		value += count
	}
	for {
		limit, err := read()
		if err != nil {
			return 0, err
		}
		if value < limit {
			return value, nil
		}
		step, err := read()
		if err != nil {
			return 0, err
		}
		value -= step
	}
}

func cameraSourceBattleAngle(direction [3]float32) (float32, error) {
	for _, value := range direction[:2] {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return 0, mainCameraUnsupported("battle camera: direction coordinates must be finite")
		}
	}
	angle := pc24.MainCameraBattleDirection(direction[0], direction[1], direction[2])
	if math.IsNaN(float64(angle)) || math.IsInf(float64(angle), 0) {
		return 0, mainCameraUnsupported("battle camera: direction is outside the arccosine domain")
	}
	return angle, nil
}
