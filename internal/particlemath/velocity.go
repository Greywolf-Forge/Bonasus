// SPDX-License-Identifier: MIT
package particlemath

func Velocity(decl, planar, speed float32) (x, y, z float32) {
	return VelocityPC24(decl, float64(planar), speed)
}
