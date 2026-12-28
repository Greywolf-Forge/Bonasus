// SPDX-License-Identifier: MIT
package nap

import "math"

type ActorTransform struct {
	Point      [3]float32
	Scale, Yaw float32
}

func (a ActorTransform) LocalVector(v [3]float32) NIFVec3 {
	s, c := math.Sincos(float64(a.Yaw))
	return NIFVec3{X: float32(c*float64(v[0])+s*float64(v[1])) / a.Scale, Y: float32(-s*float64(v[0])+c*float64(v[1])) / a.Scale, Z: v[2] / a.Scale}
}
func (a ActorTransform) LocalPoint(p [3]float32) NIFVec3 {
	for i := range p {
		p[i] -= a.Point[i]
	}
	return a.LocalVector(p)
}

func (a ActorTransform) Camera(eye, forward, up, right [3]float32) (NIFVec3, NIFMatrix3Raw) {
	s, c := math.Sincos(float64(a.Yaw))
	var basis NIFMatrix3Raw
	for col, v := range [3][3]float32{forward, up, right} {
		basis[col] = float32(c*float64(v[0]) + s*float64(v[1]))
		basis[3+col] = float32(-s*float64(v[0]) + c*float64(v[1]))
		basis[6+col] = v[2]
	}
	return a.LocalPoint(eye), basis
}
