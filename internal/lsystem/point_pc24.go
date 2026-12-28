// SPDX-License-Identifier: MIT
package lsystem

import "bonasusx5/internal/pc24"

func pointPC24(tr DefinitionTransform, v [3]float32) (out [3]float32) {
	for axis := range out {
		base := 3 * axis
		a := pc24.Round(float64(tr.Rotation[base]) * float64(v[0]))
		b := pc24.Round(float64(tr.Rotation[base+1]) * float64(v[1]))
		c := pc24.Round(float64(tr.Rotation[base+2]) * float64(v[2]))
		if axis == 0 {
			a, b = b, a
		}
		dot := float32(pc24.Round(pc24.Round(c+a) + b))
		scaled := pc24.Round(float64(tr.Scale) * float64(dot))
		if axis < 2 {
			scaled = float64(float32(scaled))
		}
		out[axis] = float32(pc24.Round(scaled + float64(tr.Translation[axis])))
	}
	return out
}
