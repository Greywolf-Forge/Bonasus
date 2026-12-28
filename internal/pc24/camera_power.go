// SPDX-License-Identifier: MIT
package pc24

import "math"

func MSVCR71CameraPower(base, exponent float64) (float64, bool) {
	switch exponent {
	case 0.5, 1, 2:
	default:
		return 0, false
	}
	bits := math.Float64bits(base)
	if bits>>63 != 0 || bits > 0x4130000000000000 ||
		(bits != 0 && bits < 0x36a0000000000000) {
		return 0, false
	}
	if bits == 0 {
		return 0, true
	}
	value, refused := msvcr71CameraPowerSSE2(base, exponent)
	return value, refused == 0
}
