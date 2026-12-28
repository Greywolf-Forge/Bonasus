//go:build !amd64

// SPDX-License-Identifier: MIT
package particlemath

import "math"

func SinCos(v float32) (s, c float32) { a, b := math.Sincos(float64(v)); return float32(a), float32(b) }
