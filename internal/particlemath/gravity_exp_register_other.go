//go:build !amd64

// SPDX-License-Identifier: MIT
package particlemath

import "math"

func GravityExpRegister(float64) GravityRegister {
	return GravityRegister{exponent: 0x7fff, fraction: ^uint64(0)}
}
func gravityMultiply(GravityRegister, float64) GravityRegister { return GravityExpRegister(0) }
func gravityAdd(GravityRegister, float64) GravityRegister      { return GravityExpRegister(0) }
func gravityStore(GravityRegister) float32                     { return float32(math.NaN()) }
func gravityReload(float32) GravityRegister                    { return GravityExpRegister(0) }
func gravityDouble(GravityRegister) float64                    { return math.NaN() }
