// SPDX-License-Identifier: MIT
package presentation

import (
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

func cameraSourceNearestAngle(first, second float32) (float64, error) {
	quotient := pc24.Mul(pc24.Sub(float64(second), float64(first)), float64(math.Float32frombits(0x3e22f983)))
	if math.IsNaN(quotient) || math.IsInf(quotient, 0) {
		return 0, mainCameraUnsupported("camera interpolation: turn quotient must be finite")
	}
	integer, fraction := math.Modf(quotient)
	if fraction < -.5 {
		integer = pc24.Sub(integer, 1)
	} else if fraction > .5 {
		integer = pc24.Add(integer, 1)
	}
	if integer < -0x1p63 || integer >= 0x1p63 {
		return 0, mainCameraUnsupported("camera interpolation: turn exceeds signed 64-bit range")
	}
	twice := int32(uint32(int64(integer)) << 1)
	product := pc24.MulWide(float64(twice), float64(math.Float32frombits(0x40490fdb)))
	return pc24.Add(product, float64(first)), nil
}

func cameraSourceInterpolateAngle(weight, current, desired float32) (float64, error) {
	radians := math.Float64frombits(0x3f91df46a2529d39)
	to := float32(pc24.MulWide(float64(desired), radians))
	from := float32(pc24.MulWide(float64(current), radians))
	nearest, err := cameraSourceNearestAngle(from, to)
	if err != nil {
		return 0, err
	}
	mixed := float32(pc24.Add(
		pc24.Mul(nearest, pc24.Sub(1, float64(weight))),
		pc24.Mul(float64(to), float64(weight)),
	))
	normalized, err := cameraSourceNormalizeAngle(mixed)
	if err != nil {
		return 0, err
	}
	return pc24.MulWide(normalized, math.Float64frombits(0x404ca5dc1a63c1f8)), nil
}

func cameraSourceYaw(smooth float32, maximum, minimum func() (float32, error)) (float64, error) {
	weight := float32(pc24.Mul(pc24.Sub(float64(smooth), -1), .5))
	high, err := cameraSourceReadFloat(maximum, "camera basis: maximum yaw")
	if err != nil {
		return 0, err
	}
	low, err := cameraSourceReadFloat(minimum, "camera basis: minimum yaw")
	if err != nil {
		return 0, err
	}
	return pc24.Add(
		pc24.Mul(pc24.Sub(1, float64(weight)), float64(low)),
		pc24.Mul(float64(high), float64(weight)),
	), nil
}

func cameraSourceInverseYaw(angle float32, maximum, minimum func() (float32, error)) (float64, error) {
	high, err := cameraSourceReadFloat(maximum, "camera interpolation: maximum yaw")
	if err != nil {
		return 0, err
	}
	low, err := cameraSourceReadFloat(minimum, "camera interpolation: minimum yaw")
	if err != nil {
		return 0, err
	}
	width := pc24.Sub(float64(high), float64(low))
	fraction := float64(0)
	if width != 0 || angle != high {
		fraction = pc24.Div(pc24.Sub(float64(angle), float64(low)), width)
	}
	return pc24.Sub(fraction, pc24.Sub(1, fraction)), nil
}

func cameraSourceInterpolateTarget(weight float32, current, desired [3]float32) [3]float32 {
	t := float64(weight)
	dx := pc24.Mul(t, float64(desired[0]))
	dy := pc24.Mul(t, float64(desired[1]))
	dz := float32(pc24.Mul(t, float64(desired[2])))
	remaining := pc24.Sub(1, t)
	cx := pc24.Mul(remaining, float64(current[0]))
	cy := float32(pc24.Mul(remaining, float64(current[1])))
	cz := float32(pc24.Mul(remaining, float64(current[2])))
	return [3]float32{
		float32(pc24.Add(cx, dx)),
		float32(pc24.Add(float64(cy), dy)),
		float32(pc24.Add(float64(cz), float64(dz))),
	}
}

func cameraSourceInterpolate(current, desired *cameraSourceBank, weight, panWeight float32, matrixMode bool, c MainCameraStartupCalls) (cameraSourceBank, error) {
	out := newCameraSourceBank()
	t := float64(weight)
	remaining := pc24.Sub(1, t)
	storedRemaining := float32(remaining)
	out.Zoom = float32(pc24.Add(pc24.Mul(remaining, float64(current.Zoom)), pc24.Mul(t, float64(desired.Zoom))))
	out.Target = cameraSourceInterpolateTarget(weight, current.Target, desired.Target)
	if panWeight != weight {

		xy := cameraSourceInterpolateTarget(panWeight, current.Target, desired.Target)
		out.Target[0], out.Target[1] = xy[0], xy[1]
	}
	if matrixMode {
		out.Matrix = nap.InterpolateCameraRotation(current.Matrix, desired.Matrix, weight)
	}
	currentSmooth, desiredSmooth := current.SmoothTurn, desired.SmoothTurn

	from, err := cameraSourceYaw(currentSmooth, c.MaximumYaw, c.MinimumYaw)
	if err != nil {
		return out, err
	}
	fromStored := float32(from)
	to, err := cameraSourceYaw(desiredSmooth, c.MaximumYaw, c.MinimumYaw)
	if err != nil {
		return out, err
	}
	toStored := float32(to)
	yaw, err := cameraSourceInterpolateAngle(weight, fromStored, toStored)
	if err != nil {
		return out, err
	}
	smooth, err := cameraSourceInverseYaw(float32(yaw), c.MaximumYaw, c.MinimumYaw)
	if err != nil {
		return out, err
	}
	out.SmoothTurn = float32(smooth)
	base, err := cameraSourceInterpolateAngle(weight, current.BaseTurn, desired.BaseTurn)
	if err != nil {
		return out, err
	}
	out.BaseTurn = float32(base)
	out.BasePitch = float32(pc24.Add(
		pc24.Mul(float64(storedRemaining), float64(current.BasePitch)),
		pc24.Mul(t, float64(desired.BasePitch)),
	))

	if current.Orthographic != desired.Orthographic {
		out.Frustum, out.Orthographic = desired.Frustum, desired.Orthographic
		out.FrustumPadding = desired.FrustumPadding
		out.frustumKnown, out.paddingKnown = desired.frustumKnown, desired.paddingKnown
	} else {
		out.Orthographic = 0
		out.Orthographic = desired.Orthographic
		if !current.frustumKnown || !desired.frustumKnown {
			return out, mainCameraUnsupported("camera interpolation: frustum planes are uninitialized")
		}
		for i := range out.Frustum {
			out.Frustum[i] = float32(pc24.Add(
				pc24.Mul(remaining, float64(current.Frustum[i])),
				pc24.Mul(t, float64(desired.Frustum[i])),
			))
		}
		out.frustumKnown, out.paddingKnown = true, false
	}

	for i := range out.Viewport {
		out.Viewport[i] = float32(pc24.Add(
			pc24.Mul(remaining, float64(current.Viewport[i])),
			pc24.Mul(t, float64(desired.Viewport[i])),
		))
	}
	if !current.centerKnown || !desired.centerKnown {
		return out, mainCameraUnsupported("camera interpolation: center is uninitialized")
	}

	dx := float32(pc24.Mul(float64(desired.Center[0]), t))
	dy := float32(pc24.Mul(float64(desired.Center[1]), t))
	cx := float32(pc24.Mul(float64(current.Center[0]), remaining))
	cy := float32(pc24.Mul(float64(current.Center[1]), remaining))
	out.Center = [2]float32{float32(pc24.Add(float64(dx), float64(cx))), float32(pc24.Add(float64(cy), float64(dy)))}
	out.centerKnown = true
	out.Flags = desired.Flags
	if c.Maximum == nil {
		return out, mainCameraUnsupported("camera interpolation: maximum distance is unavailable during projection update")
	}
	if matrixMode {

		distance, err := cameraSourceDistance(out.Zoom, c.Maximum, c.rebuild().Minimum)
		if err != nil {
			return out, err
		}
		out.Eye = cameraSourceEye(out.Target, out.Matrix, float32(distance))
		return out, nil
	}
	if err = out.rebuild(c.rebuild()); err != nil {
		return out, err
	}
	return out, nil
}
