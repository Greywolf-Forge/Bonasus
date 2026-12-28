//go:build !amd64

// SPDX-License-Identifier: MIT
package pc24

import "math"

func MotionBlurSection(x, y, dx, dy, inverse float32, lateral *[6]float32) (points [6][2]float32) {
	for i := range points {
		points[i] = [2]float32{float32(math.NaN()), float32(math.NaN())}
	}
	return
}
