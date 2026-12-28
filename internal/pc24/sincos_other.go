//go:build !amd64

// SPDX-License-Identifier: MIT
package pc24

import "math"

func SinCos(angle float64) (float32, float32) {
	return float32(math.NaN()), float32(math.NaN())
}
