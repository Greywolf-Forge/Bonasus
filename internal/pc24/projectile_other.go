//go:build !amd64

// SPDX-License-Identifier: MIT
package pc24

import "math"

func ProjectileArc(tWide float64, arc float32) (float32, float32) {
	return float32(math.NaN()), float32(math.NaN())
}
