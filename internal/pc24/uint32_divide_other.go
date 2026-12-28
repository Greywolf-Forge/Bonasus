//go:build !amd64

// SPDX-License-Identifier: MIT
package pc24

import "math"

func DivUint32(numerator, denominator uint32) float32 { return float32(math.NaN()) }
