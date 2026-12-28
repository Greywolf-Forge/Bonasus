//go:build !amd64

// SPDX-License-Identifier: MIT
package pc24

import "math"

func CounterSeconds(ticks, frequency int64) float32 { return float32(math.NaN()) }

func HighlightPulse(seconds float32) float32 { return float32(math.NaN()) }
