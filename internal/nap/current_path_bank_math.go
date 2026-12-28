// SPDX-License-Identifier: MIT
package nap

import (
	"math"

	"bonasusx5/internal/pc24"
)

func currentPathBankAngle(direction int32, maximum, curvature, metric, scale float32) float32 {
	angle := pc24.MulInt32F32(direction, maximum)
	if curvature < metric {
		angle = pc24.AtanRatioMul2(curvature, metric, angle, scale)
	}
	return angle
}

func currentPathBankRotation(axis [3]float32, angle float32) (NIFMatrix3Raw, error) {
	if !finite32(angle) || math.Abs(float64(angle)) >= 0x1p63 {
		return NIFMatrix3Raw{}, unsupportedCurrent("Path banking angle exceeds the source FSINCOS range")
	}
	sin, cos := pc24.SinCos(float64(angle))
	if !finite32(sin) || !finite32(cos) {
		return NIFMatrix3Raw{}, unsupportedCurrent("Path banking requires its native FSINCOS operator")
	}
	add, sub, mul := pc24.Add, pc24.Sub, pc24.Mul
	x, y, z := float64(axis[0]), float64(axis[1]), float64(axis[2])
	s, c := float64(sin), float64(cos)
	t := sub(1, c)
	xt := mul(x, t)
	xy := mul(y, xt)
	xz := float32(mul(xt, z))
	yz := float32(mul(mul(t, y), z))
	sx := float32(mul(s, x))
	sy := float32(mul(s, y))
	sz := mul(s, z)
	diagonal := func(v float64) float32 { return float32(add(mul(mul(v, v), t), c)) }
	return NIFMatrix3Raw{
		diagonal(x), float32(add(sz, xy)), float32(sub(float64(xz), float64(sy))),
		float32(sub(xy, sz)), diagonal(y), float32(add(float64(sx), float64(yz))),
		float32(add(float64(sy), float64(xz))), float32(sub(float64(yz), float64(sx))), diagonal(z),
	}, nil
}
