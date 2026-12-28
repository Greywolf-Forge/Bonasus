// SPDX-License-Identifier: MIT
package nap

import "bonasusx5/internal/pc24"

func currentX87QuietNaN(a, b float64) (float64, bool) {
	return pc24.QuietNaN(a, b)
}

func currentX87Add(a, b float64) float64 {
	if v, ok := currentX87QuietNaN(a, b); ok {
		return v
	}
	return pc24.Add(a, b)
}
func currentX87Mul(a, b float64) float64 { return pc24.X87Mul(a, b) }
func currentX87Sub(a, b float64) float64 {
	if v, ok := currentX87QuietNaN(a, b); ok {
		return v
	}
	return pc24.Sub(a, b)
}
