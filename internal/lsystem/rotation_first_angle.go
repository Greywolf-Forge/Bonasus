// SPDX-License-Identifier: MIT
package lsystem

import (
	"bonasusx5/internal/pc24"
	"math"
)

func RotationFirstAnglePC24(m [9]float32) float32 {
	if !(m[6] > -1) {
		return float32(rotationPolynomialAtan2(-m[1], m[2]))
	}
	if m[6] < 1 {
		return float32(-rotationPolynomialAtan2(m[3], m[0]))
	}
	return float32(-rotationPolynomialAtan2(-m[1], m[2]))
}

func rotationPolynomialAtan2(y, x float32) float64 {
	pi := float64(math.Float32frombits(0x40490fdb))
	half := float64(math.Float32frombits(0x3fc90fdb))
	if x == 0 && y == 0 {
		return 0
	}
	var ratio, base float64
	if !(math.Abs(float64(x)) < math.Abs(float64(y))) {
		ratio = pc24.Div(float64(y), float64(x))
		if ratio == 0 {
			if x <= 0 {
				return pi
			}
			return 0
		}
	} else {
		ratio = pc24.Div(float64(x), float64(y))
		if ratio <= 0 {
			if ratio >= 0 {
				if y > 0 {
					return half
				}
				return -half
			}
			base = -half
		} else {
			base = half
		}
	}
	square := pc24.Mul(ratio, ratio)
	word := func(bits uint32) float64 { return float64(math.Float32frombits(bits)) }
	value := pc24.Sub(pc24.Mul(word(0x3caaae5f), square), word(0x3dae5a36))
	value = pc24.Add(pc24.Mul(value, square), word(0x3e3876e2))
	value = pc24.Sub(pc24.Mul(value, square), word(0x3ea91d04))
	value = pc24.Add(pc24.Mul(value, square), word(0x3f7ff738))
	value = pc24.Mul(value, ratio)
	if base != 0 {
		value = pc24.Sub(base, value)
	}
	if y < 0 && x < 0 {
		value = pc24.Sub(value, pi)
	}
	if y > 0 && x < 0 {
		value = pc24.Add(value, pi)
	}
	return value
}
