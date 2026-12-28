//go:build !amd64

// SPDX-License-Identifier: MIT
package particlemath

import "math"

func StartupAngles() (float32, float32) {
	n := float32(math.NaN())
	return n, n
}
