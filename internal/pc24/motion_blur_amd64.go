//go:build amd64

// SPDX-License-Identifier: MIT
package pc24

func MotionBlurSection(x, y, dx, dy, inverse float32, lateral *[6]float32) (points [6][2]float32)
