//go:build !amd64

// SPDX-License-Identifier: MIT
package pc24

func msvcr71CameraPowerSSE2(base, exponent float64) (float64, uint32) {
	return 0, 1
}

func MulWide(a, b float64) float64 {
	panic("source camera F64 multiplication requires the qualified x87 backend")
}
