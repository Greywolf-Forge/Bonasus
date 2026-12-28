// SPDX-License-Identifier: MIT
package pc24

import "math"

func Length3(v [3]float32) float64 {
	x, y, z := float64(v[0]), float64(v[1]), float64(v[2])
	return Sqrt(Add(Add(Mul(x, x), Mul(y, y)), Mul(z, z)))
}

func Normalize3(v [3]float32) ([3]float32, float64) {
	length := Length3(v)
	if length <= float64(math.Float32frombits(0x358637bd)) {
		return [3]float32{}, 0
	}
	reciprocal := Div(1, length)
	for index := range v {
		v[index] = float32(Mul(float64(v[index]), reciprocal))
	}
	return v, length
}
