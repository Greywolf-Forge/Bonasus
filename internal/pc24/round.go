// SPDX-License-Identifier: MIT

package pc24

import "math"

func Round(x float64) float64 {
	const half = uint64(1) << 28
	const discarded = half*2 - 1
	bits := math.Float64bits(x)
	if bits&discarded == 0 {
		return x
	}

	const minNormalFloat32Bits = uint64(0x3810000000000000)
	const maxFiniteFloat32Bits = uint64(0x47efffffe0000000)
	magnitude := bits & 0x7fffffffffffffff
	if magnitude >= minNormalFloat32Bits && magnitude <= maxFiniteFloat32Bits {
		return float64(float32(x))
	}

	if bits&0x7ff0000000000000 == 0x7ff0000000000000 {
		return x
	}
	return math.Float64frombits((bits + half - 1 + ((bits >> 29) & 1)) &^ discarded)
}
