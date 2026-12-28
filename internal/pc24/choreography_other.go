//go:build !amd64

// SPDX-License-Identifier: MIT
package pc24

import "math"

func ExpSelectionWeight(draw float32, last uint32) float64 { return math.NaN() }
func SinThenCos(angle float64) (float32, float32)          { return float32(math.NaN()), float32(math.NaN()) }
func CosThenSin(angle float64) (float32, float32)          { return float32(math.NaN()), float32(math.NaN()) }
