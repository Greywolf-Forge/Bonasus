//go:build !amd64

// SPDX-License-Identifier: MIT
package particlemath

import "math"

func VelocityPC24(decl float32, planar float64, speed float32) (x, y, z float32) {
	v := float32(math.NaN())
	return v, v, v
}
func PolarAxis(polar, azimuth float32) (x, y, z float32) { v := float32(math.NaN()); return v, v, v }

func GravityExp(value float32) float32 { return float32(math.NaN()) }
