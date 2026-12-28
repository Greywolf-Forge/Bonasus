// SPDX-License-Identifier: MIT
package lsystem

import (
	"bonasusx5/internal/pc24"
	"math"
)

func InverseInstanceRotationPC24(m [9]float32) (out [9]float32, ok bool) {
	cofactor := func(a, b, c, d int) float32 {
		return float32(pc24.Sub(pc24.Mul(float64(m[a]), float64(m[b])),
			pc24.Mul(float64(m[c]), float64(m[d]))))
	}
	out[0] = cofactor(4, 8, 7, 5)
	out[1] = cofactor(7, 2, 8, 1)
	out[2] = cofactor(5, 1, 4, 2)
	out[3] = cofactor(5, 6, 8, 3)
	out[4] = cofactor(0, 8, 6, 2)
	out[5] = cofactor(3, 2, 5, 0)
	out[6] = cofactor(7, 3, 4, 6)
	out[7] = cofactor(6, 1, 7, 0)
	out[8] = cofactor(4, 0, 3, 1)
	det := pc24.Add(pc24.Add(pc24.Mul(float64(out[6]), float64(m[2])),
		pc24.Mul(float64(out[0]), float64(m[0]))), pc24.Mul(float64(out[3]), float64(m[1])))
	if math.Abs(det) <= float64(math.Float32frombits(0x358637bd)) {
		return out, false
	}

	reciprocal := pc24.Div(1, det)
	for i := range out {
		out[i] = float32(pc24.Mul(reciprocal, float64(out[i])))
	}
	return out, true
}
