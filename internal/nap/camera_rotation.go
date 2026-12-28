// SPDX-License-Identifier: MIT
package nap

import "bonasusx5/internal/pc24"

func InterpolateCameraRotation(current, desired NIFMatrix3Raw, weight float32) NIFMatrix3Raw {
	a, b := lookAtQuaternion24(current), lookAtQuaternion24(desired)

	dot := func(x, y [4]float32) float64 {
		v := pc24.Mul(float64(x[3]), float64(y[3]))
		for i := 2; i >= 0; i-- {
			v = pc24.Add(v, pc24.Mul(float64(x[i]), float64(y[i])))
		}
		return v
	}
	if dot(a, b) < 0 {
		for i := range a {
			a[i] = -a[i]
		}
	}
	var q [4]float32
	remaining := float32(pc24.Sub(1, float64(weight)))
	for i := range q {
		x := float32(pc24.Mul(float64(remaining), float64(a[i])))
		y := float32(pc24.Mul(float64(weight), float64(b[i])))
		q[i] = float32(pc24.Add(float64(x), float64(y)))
	}
	inv := float32(pc24.Div(1, pc24.Sqrt(dot(q, q))))
	for i := range q {
		q[i] = float32(pc24.Mul(float64(q[i]), float64(inv)))
	}
	return matrix24(q)
}
