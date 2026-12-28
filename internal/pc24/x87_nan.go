// SPDX-License-Identifier: MIT
package pc24

import "math"

func QuietNaN(a, b float64) (float64, bool) {
	if !math.IsNaN(a) {
		return b, math.IsNaN(b)
	}
	if !math.IsNaN(b) {
		return a, true
	}
	const magnitude = uint64(1)<<63 - 1
	aw, bw := math.Float64bits(a), math.Float64bits(b)
	if aw&magnitude > bw&magnitude || aw&magnitude == bw&magnitude && aw <= bw {
		return a, true
	}
	return b, true
}

func X87Mul(a, b float64) float64 {
	if v, ok := QuietNaN(a, b); ok {
		return v
	}
	return Mul(a, b)
}
func X87Div(a, b float64) float64 {
	if v, ok := QuietNaN(a, b); ok {
		return v
	}
	return Div(a, b)
}
