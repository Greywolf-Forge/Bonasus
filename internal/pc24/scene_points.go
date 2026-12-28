// SPDX-License-Identifier: MIT
package pc24

func ScaledRotation(r [9]float32, scale float32) [9]float32 {
	for i, v := range r {
		r[i] = float32(Mul(float64(v), float64(scale)))
	}
	return r
}

func TransformPoint(r [9]float32, p [3]float32, translation *[3]float32) (out [3]float32) {
	for a := range out {
		i := a * 3
		xy := Add(Mul(float64(p[0]), float64(r[i])), Mul(float64(p[1]), float64(r[i+1])))
		value := Add(xy, Mul(float64(p[2]), float64(r[i+2])))
		if translation != nil {
			value = Add(value, float64(translation[a]))
		}
		out[a] = float32(value)
	}
	return out
}
