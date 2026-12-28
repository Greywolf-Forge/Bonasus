//go:build !amd64

// SPDX-License-Identifier: MIT
package particlemath

import "math"

func RotationPolar(polar float64) (z, radius float32) {
	v := float32(math.NaN())
	return v, v
}
func RotationAzimuthCos(azimuth float64, radius float32) float32 {
	return float32(math.NaN())
}
func RotationAzimuthSin(azimuth float64, radius float32) float32 {
	return float32(math.NaN())
}
