//go:build !amd64

// SPDX-License-Identifier: MIT
package pc24

import "math"

func RotateAddXY(x, y, ox, oy, angle float32, wide bool) (float32, float32) {
	return float32(math.NaN()), float32(math.NaN())
}
