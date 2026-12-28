//go:build amd64

// SPDX-License-Identifier: MIT
package particlemath

func RotationPolar(polar float64) (z, radius float32)

func RotationAzimuthCos(azimuth float64, radius float32) float32
func RotationAzimuthSin(azimuth float64, radius float32) float32
