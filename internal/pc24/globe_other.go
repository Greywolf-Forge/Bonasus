//go:build !amd64

// SPDX-License-Identifier: MIT
package pc24

func GlobeChordRadius(angle, spacing float32, aspect float64) float32 {
	panic("Globe x87 chord radius requires the qualified amd64 backend")
}
func GlobeSineRowSum(count uint32, angle float32) float64 {
	panic("Globe x87 sine row sum requires the qualified amd64 backend")
}
