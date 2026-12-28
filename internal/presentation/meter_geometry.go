// SPDX-License-Identifier: MIT
package presentation

import "bonasusx5/internal/pc24"

func segmentedMeterAt(n int, typeGaps bool, outerWidth, width, height, margin float32,
	background [4]float32, colors func(int) [4]float32, fraction func(int) float32, centered bool,
) ([]BarVertex, []int32) {
	vertices := make([]BarVertex, 0, 2*n+6)
	indices := make([]int32, 0, 6*n+6)
	pair := func(x, hi, lo, z, u float32, color [4]float32) {
		if centered {
			x, hi, lo = x-width*.5, hi-height*.5, lo-height*.5
		}
		vertices = append(vertices, BarVertex{[3]float32{x, hi, z}, color, [2]float32{u, 1}},
			BarVertex{[3]float32{x, lo, z}, color, [2]float32{u, 0}})
	}
	quad := func(a int32) { indices = append(indices, a, a+1, a+3, a, a+3, a+2) }
	pair(0, height, 0, 0, 0, background)
	pair(outerWidth, height, 0, 0, 1, background)
	quad(0)
	high := float32(pc24.Sub(float64(height), float64(margin)))
	pair(margin, high, margin, 3, 0, colors(0))
	at := meterUpperFraction(fraction(0))
	for i := 0; i < n; i++ {
		x := pc24.Mul(float64(at), float64(width))
		if !typeGaps || i%2 == 0 {
			x = pc24.Sub(x, float64(margin))
		}
		pair(float32(x), high, margin, 3, 1, colors(min(i+1, n-1)))
		quad(int32(4 + 2*i))

		if next := i + 1; typeGaps && next%2 == 0 && next < n {
			spill := float32(pc24.Add(float64(at), float64(fraction(next))))
			at = meterUpperFraction(spill)
		}
	}
	return vertices, indices
}

func meterUpperFraction(value float32) float32 {
	if value < 1 {
		return value
	}
	return 1
}
