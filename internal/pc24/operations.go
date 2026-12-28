// SPDX-License-Identifier: MIT
package pc24

import "math"

func Add(a, b float64) float64 { return Round(a + b) }
func Sub(a, b float64) float64 { return Round(a - b) }
func Mul(a, b float64) float64 { return Round(a * b) }
func Div(a, b float64) float64 { return Round(a / b) }
func Sqrt(a float64) float64   { return Round(math.Sqrt(a)) }
