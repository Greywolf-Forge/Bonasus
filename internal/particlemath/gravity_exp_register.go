// SPDX-License-Identifier: MIT
package particlemath

type GravityRegister struct {
	fraction uint64
	exponent uint16
}

func (v GravityRegister) Finite() bool                  { return v.exponent&0x7fff != 0x7fff }
func (v GravityRegister) NaN() bool                     { return !v.Finite() && v.fraction != 1<<63 }
func (v GravityRegister) Mul(x float64) GravityRegister { return gravityMultiply(v, x) }
func (v GravityRegister) Add(x float64) GravityRegister { return gravityAdd(v, x) }
func (v GravityRegister) Float32() float32              { return gravityStore(v) }
func (v GravityRegister) Spill() GravityRegister        { return gravityReload(gravityStore(v)) }
func (v GravityRegister) Float64() float64              { return gravityDouble(v) }
