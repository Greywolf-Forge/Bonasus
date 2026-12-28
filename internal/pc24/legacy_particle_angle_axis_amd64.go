// SPDX-License-Identifier: MIT
package pc24

const LegacyParticleAngleAxisAvailable = true

func LegacyParticleAngleAxis(q [4]float32, pi float32) (out [4]float32) {
	out[0], out[1], out[2], out[3] = legacyParticleAngleAxis(q[0], q[1], q[2], q[3], pi)
	return
}

func legacyParticleAngleAxis(w, x, y, z, pi float32) (angle, ax, ay, az float32)
