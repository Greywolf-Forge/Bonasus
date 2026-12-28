//go:build !amd64

// SPDX-License-Identifier: MIT
package pc24

const LegacyParticleAngleAxisAvailable = false

func LegacyParticleAngleAxis(q [4]float32, pi float32) (out [4]float32) {
	panic("legacy particle angle/axis requires the qualified amd64 x87 backend")
}
