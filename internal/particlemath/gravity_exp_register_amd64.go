//go:build amd64

// SPDX-License-Identifier: MIT
package particlemath

func GravityExpRegister(value float64) (out GravityRegister)
func gravityMultiply(a GravityRegister, b float64) (out GravityRegister)
func gravityAdd(a GravityRegister, b float64) (out GravityRegister)
func gravityStore(a GravityRegister) (out float32)
func gravityReload(a float32) (out GravityRegister)
func gravityDouble(a GravityRegister) (out float64)
