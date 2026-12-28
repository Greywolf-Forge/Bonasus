// SPDX-License-Identifier: MIT
package lsystem

import (
	"bonasusx5/internal/pc24"
	"math"
)

func FitSceneVertexBound(vertices [][3]float32) SceneBound {
	if len(vertices) == 0 {
		return SceneBound{}
	}
	lo, hi := vertices[0], vertices[0]
	for _, v := range vertices[1:] {
		for k, a := range v {
			if a < lo[k] {
				lo[k] = a
			}
			if a > hi[k] {
				hi[k] = a
			}
		}
	}
	var bound SceneBound
	for k := range lo {
		sum := pc24.Add(float64(lo[k]), float64(hi[k]))
		if k != 2 {

			sum = float64(float32(sum))
		}
		bound.Center[k] = float32(pc24.Mul(sum, .5))
	}
	var square float64
	for _, v := range vertices {
		var dx [3]float64
		for k, a := range v {
			d := pc24.Sub(float64(a), float64(bound.Center[k]))
			dx[k] = pc24.Mul(d, d)
		}
		d := pc24.Add(pc24.Add(dx[2], dx[1]), dx[0])
		if d > square {
			square = float64(float32(d))
		}
	}
	bound.Radius = float32(math.Sqrt(square))
	return bound
}
