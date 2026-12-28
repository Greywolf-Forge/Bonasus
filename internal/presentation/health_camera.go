// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

type WorldCameraCurrent struct {
	Look                 CameraLookCurrent
	Zoom                 CameraZoomCurrent
	Present              bool
	SmoothTurn, BaseTurn float32
}

type WorldCameraScript struct {
	PrepareGlobe                      bool `json:",omitempty"`
	Known                             bool
	DesiredBaseTurn, DesiredBasePitch float32
	GlobePhase                        GlobePhase
	CanToggleGlobe                    bool
}

type CameraZoomCurrent struct {
	Known bool
	Value float32
}

func HealthBillboardAngle(current WorldCameraCurrent, maximum, minimum float32) (float32, error) {
	if !current.Present {
		return 0, errors.New("health billboard has no applied camera control words")
	}
	t := float64(float32(pc24.Mul(pc24.Sub(float64(current.SmoothTurn), -1), .5)))
	yaw := pc24.Add(pc24.Mul(float64(maximum), t), pc24.Mul(pc24.Sub(1, t), float64(minimum)))
	return float32(pc24.Mul(pc24.Add(yaw, float64(current.BaseTurn)), math.Float64frombits(0x3f91df46a2529d39))), nil
}

func (v OrdinaryLens) appliedCameraCurrent(turn float64, offensive bool) WorldCameraCurrent {
	angle := float32(turn * 180 / math.Pi)
	minimum, maximum := float64(float32(v.MinYaw)), float64(float32(v.MaxYaw))
	if !offensive {
		angle = float32(pc24.Add(float64(angle), pc24.Mul(pc24.Add(minimum, maximum), .5)))
	}
	width := pc24.Sub(maximum, minimum)
	fraction := float64(0)
	if width == 0 {
		if float64(angle) != maximum {
			return WorldCameraCurrent{}
		}
	} else {
		fraction = pc24.Div(pc24.Sub(float64(angle), minimum), width)
	}
	smooth := float32(pc24.Sub(fraction, pc24.Sub(1, fraction)))
	return WorldCameraCurrent{Present: true, SmoothTurn: smooth, BaseTurn: 0}
}

func HealthBillboardOffset(angle, radius, height float32, eye [3]float32) [3]float32 {
	x, y := pc24.HealthBillboardRadial(angle, radius)
	out := [3]float32{x, y, 0}
	var toward [3]float64
	for i := range toward {
		toward[i] = float64(float32(pc24.Sub(float64(eye[i]), float64(out[i]))))
	}
	length := pc24.Sqrt(pc24.Add(pc24.Add(pc24.Mul(toward[0], toward[0]), pc24.Mul(toward[1], toward[1])), pc24.Mul(toward[2], toward[2])))
	if length > float64(math.Float32frombits(0x358637bd)) {
		inverse := pc24.Div(1, length)
		for i := range toward {
			toward[i] = float64(float32(pc24.Mul(toward[i], inverse)))
		}
	} else {
		toward = [3]float64{}
	}
	for i := range out {
		product := pc24.Mul(toward[i], 0)
		if i != 0 {
			product = float64(float32(product))
		}
		out[i] = float32(pc24.Add(product, float64(out[i])))
	}
	out[2] = float32(pc24.Add(float64(out[2]), float64(height)))
	return out
}
