//go:build !amd64

// SPDX-License-Identifier: MIT
package particlemath

import "math"

func SpawnDirection(theta float32, phi float64) (x, y, z float32) {
	v := float32(math.NaN())
	return v, v, v
}
