// SPDX-License-Identifier: MIT
package presentation

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"math"
)

func cameraSourceNormalizeAngle(angle float32) (float64, error) {
	quotient := pc24.Mul(float64(angle), float64(math.Float32frombits(0x3e22f983)))
	if math.IsNaN(quotient) || math.IsInf(quotient, 0) {
		return 0, &nap.UnsupportedCurrent{Operation: "camera distance: turn quotient must be finite"}
	}
	integer, fraction := math.Modf(quotient)
	if fraction < -.5 {
		integer = pc24.Sub(integer, 1)
	} else if fraction > .5 {
		integer = pc24.Add(integer, 1)
	}
	if integer < -0x1p63 || integer >= 0x1p63 {
		return 0, &nap.UnsupportedCurrent{Operation: "camera distance: turn exceeds signed 64-bit range"}
	}
	twice := int32(uint32(int64(integer)) << 1)
	product := pc24.MulWide(float64(twice), float64(math.Float32frombits(0x40490fdb)))
	return pc24.Sub(float64(angle), product), nil
}

func cameraSourceNormZYX(v [3]float64) float64 {
	return pc24.Sqrt(pc24.Add(pc24.Add(pc24.Mul(v[2], v[2]), pc24.Mul(v[1], v[1])), pc24.Mul(v[0], v[0])))
}

func cameraSourceMetric(current, desired *cameraSourceBank) (float64, error) {
	if !current.centerKnown || !desired.centerKnown {
		return 0, &nap.UnsupportedCurrent{Operation: "camera distance: center is uninitialized"}
	}
	s := func(v float64) float64 { return float64(float32(v)) }
	var eye, target [3]float64
	for i := range eye {
		eye[i] = s(pc24.Sub(float64(desired.Eye[i]), float64(current.Eye[i])))
	}
	cx := s(pc24.Sub(float64(desired.Center[0]), float64(current.Center[0])))
	cy := s(pc24.Sub(float64(desired.Center[1]), float64(current.Center[1])))
	for i := range target {
		target[i] = s(pc24.Sub(float64(desired.Target[i]), float64(current.Target[i])))
	}
	smooth := s(math.Abs(pc24.Sub(float64(desired.SmoothTurn), float64(current.SmoothTurn))))
	radians := math.Float64frombits(0x3f91df46a2529d39)
	degrees := math.Float64frombits(0x404ca5dc1a63c1f8)
	baseRadians := float32(pc24.MulWide(pc24.Sub(float64(desired.BaseTurn), float64(current.BaseTurn)), radians))
	normalized, err := cameraSourceNormalizeAngle(baseRadians)
	if err != nil {
		return 0, err
	}
	base := s(math.Abs(pc24.MulWide(normalized, degrees)))
	pitch := math.Abs(pc24.Sub(float64(desired.BasePitch), float64(current.BasePitch)))
	angular := pc24.Mul(pc24.Add(pc24.Add(pitch, pc24.MulWide(smooth, degrees)), base), .5)
	targetNorm, eyeNorm := cameraSourceNormZYX(target), cameraSourceNormZYX(eye)
	center := pc24.Mul(pc24.Sqrt(pc24.Add(pc24.Mul(cy, cy), pc24.Mul(cx, cx))), 100)
	return pc24.Add(pc24.Add(pc24.Add(angular, targetNorm), eyeNorm), center), nil
}

func cameraSourceTravelExceeds(current, desired *cameraSourceBank, readMaxTravel func() (float32, error)) (bool, error) {
	x := pc24.Sub(float64(desired.Eye[0]), float64(current.Eye[0]))
	y := pc24.Sub(float64(desired.Eye[1]), float64(current.Eye[1]))
	z := pc24.Sub(float64(desired.Eye[2]), float64(current.Eye[2]))
	eye := float32(pc24.Sqrt(pc24.Add(pc24.Add(pc24.Mul(y, y), pc24.Mul(x, x)), pc24.Mul(z, z))))
	tx := pc24.Sub(float64(desired.Target[0]), float64(current.Target[0]))
	ty := pc24.Sub(float64(desired.Target[1]), float64(current.Target[1]))
	tz := pc24.Sub(float64(desired.Target[2]), float64(current.Target[2]))
	targetWide := pc24.Sqrt(pc24.Add(pc24.Add(pc24.Mul(tx, tx), pc24.Mul(tz, tz)), pc24.Mul(ty, ty)))
	target := float32(targetWide)
	minimum := eye
	if targetWide < float64(eye) {
		minimum = target
	}
	maximum, err := readMaxTravel()
	if err != nil {
		return false, err
	}
	return maximum < minimum, nil
}
