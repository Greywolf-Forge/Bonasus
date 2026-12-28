//go:build !amd64

// SPDX-License-Identifier: MIT
package pc24

import "math"

func MulInt32F32(integer int32, factor float32) float32 { return float32(math.NaN()) }

func AtanRatioMul2(numerator, denominator, firstScale, secondScale float32) float32 {
	return float32(math.NaN())
}
