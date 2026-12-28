//go:build !amd64

// SPDX-License-Identifier: MIT
package pc24

import "math"

func TrailOffsets(angle, width float32) (float64, float32) { return math.NaN(), float32(math.NaN()) }
func TrailOpacity(age, falloff float32) float64            { return math.NaN() }
