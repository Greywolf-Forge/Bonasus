//go:build amd64

// SPDX-License-Identifier: MIT
package particlemath

func VelocityPC24(decl float32, planar float64, speed float32) (x, y, z float32)

func PolarAxis(polar, azimuth float32) (x, y, z float32)

func GravityExp(value float32) float32
