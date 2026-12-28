//go:build !amd64

// SPDX-License-Identifier: MIT
package pc24

import "math"

func Atan2Add(y, x, add float32) float32 { return float32(math.NaN()) }

func Atan2(y, x float32) float32 { return float32(math.NaN()) }

func Atan2Add2(y, x, first, second float32) float32 { return float32(math.NaN()) }
