//go:build !amd64

// SPDX-License-Identifier: MIT
package pc24

import "math"

func AcosFinite32(w float32) float32 { return float32(math.NaN()) }
