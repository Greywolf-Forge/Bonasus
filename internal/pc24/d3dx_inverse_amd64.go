//go:build amd64

// SPDX-License-Identifier: MIT
package pc24

import "math"

func D3DXMatrixInverseSSE(out *[16]float32, determinant *float32, in *[16]float32) bool {
	m := *in
	x2 := inverseSSE4{m[2], m[3], m[6], m[7]}
	x4 := inverseSSE4{m[10], m[11], m[14], m[15]}
	x3 := inverseSSE4{m[8], m[9], m[12], m[13]}
	x1 := inverseSSE4{m[0], m[1], m[4], m[5]}

	x5 := inverseSSE4{x2[0], x2[2], x4[0], x4[2]}
	x4 = inverseSSE4{x4[1], x4[3], x2[1], x2[3]}
	x2 = x4.mul(x5).swapPairs()
	x6 := x2.swapHalves()
	x7 := x3
	x3 = inverseSSE4{x3[1], x3[3], x1[1], x1[3]}
	x1 = inverseSSE4{x1[0], x1[2], x7[0], x7[2]}
	x7 = x3
	x3 = x3.mul(x6)
	x6 = x6.mul(x1)
	savedD0 := x6
	x6 = x7
	x7 = x7.mul(x2)
	x2 = x2.mul(x1)
	x3 = x3.sub(x7)
	x7 = x6.mul(x5)
	x5 = x5.swapHalves()
	x7 = x7.swapPairs()
	savedC0 := x2
	x2 = x4.mul(x7)
	x2 = x2.add(x3)
	x3 = x7
	x7 = x7.swapHalves()
	x3 = x3.mul(x1)
	savedB0 := x3
	x3 = x4.mul(x7)
	x7 = x7.mul(x1)
	x2 = x2.sub(x3)
	x3 = x6.swapHalves()
	x3 = x3.mul(x4).swapPairs()
	savedA0 := x7
	x7 = x5
	x5 = x5.mul(x3)
	x5 = x5.add(x2)
	x2 = x3
	x3 = x3.swapHalves()
	x2 = x2.mul(x1)
	saved90 := x4
	x4 = x7
	x7 = x7.mul(x3)
	x3 = x3.mul(x1)
	x5 = x5.sub(x7)
	x3 = x3.sub(x2)
	x2 = x1

	x1 = x1.mul(x5)
	x3 = x3.swapHalves()
	x7 = x1
	x1 = x1.swapHalves()
	savedE0 := x5
	x1 = x1.add(x7)
	x5 = x1
	x1 = x1.swapPairs()
	det := float32(x1[0] + x5[0])

	x5 = x6.mul(x2).swapPairs()
	x7 = x5
	x5 = x5.swapHalves()
	saved80 := x4
	x4 = saved90
	saved70 := x6
	x6 = x4.mul(x7)
	x6 = x6.add(x3)
	x3 = x4.mul(x5)
	x3 = x3.sub(x6)
	x6 = x4.mul(x2).swapPairs()
	saved60 := x5
	x5 = saved70
	saved50 := x7
	x7 = x6.mul(x5)
	x7 = x7.add(x3)
	x3 = x6.swapHalves()
	saved40 := x4
	x4 = x5
	x5 = x5.mul(x3)
	saved30 := x4
	x4 = x6
	x6 = x7.sub(x5)
	x5 = savedD0
	x7 = savedC0
	x5 = x5.sub(x7).swapHalves()
	x7 = saved80
	x4 = x4.mul(x7)
	x3 = x3.mul(x7)
	x5 = x5.sub(x4)
	x2 = x2.mul(x7)
	x3 = x3.add(x5)
	x2 = x2.swapPairs()
	x4 = x2.swapHalves()
	x5 = saved40
	saved20 := x6
	x6 = x5
	x5 = x5.mul(x2)
	x6 = x6.mul(x4)
	x5 = x5.add(x3)
	x3 = x4
	x4 = x5.sub(x6)
	x5 = savedA0
	x6 = savedB0
	x5 = x5.sub(x6).swapHalves()
	x6 = saved50.mul(x7)
	x6 = x6.sub(x5)
	x5 = saved60
	x7 = x7.mul(x5)
	x6 = x6.sub(x7)
	x5 = saved30
	x2 = x2.mul(x5)
	x5 = x5.mul(x3)
	x6 = x6.sub(x2)
	x2 = x5.add(x6)
	x6 = saved20

	if det == 0 || math.IsNaN(float64(det)) {
		return false
	}
	if determinant != nil {
		*determinant = det
	}
	x1 = savedE0

	reciprocal := det
	d3dxReciprocalSSE(&reciprocal)
	square := float32(reciprocal * reciprocal)
	product := float32(det * square)
	twice := float32(reciprocal + reciprocal)
	scale := float32(twice - product)
	factor := inverseSSE4{scale, scale, scale, scale}

	x1 = x1.mul(factor)
	copy(out[0:4], x1[:])
	x4 = x4.mul(factor)
	copy(out[4:8], x4[:])
	x6 = x6.mul(factor)
	copy(out[8:12], x6[:])
	x5 = factor.mul(x2)
	copy(out[12:16], x5[:])
	return true
}

type inverseSSE4 [4]float32

func (a inverseSSE4) mul(b inverseSSE4) inverseSSE4 {
	for i := range a {
		a[i] = float32(a[i] * b[i])
	}
	return a
}

func (a inverseSSE4) add(b inverseSSE4) inverseSSE4 {
	for i := range a {
		a[i] = float32(a[i] + b[i])
	}
	return a
}

func (a inverseSSE4) sub(b inverseSSE4) inverseSSE4 {
	for i := range a {
		a[i] = float32(a[i] - b[i])
	}
	return a
}

func (a inverseSSE4) swapPairs() inverseSSE4  { return inverseSSE4{a[1], a[0], a[3], a[2]} }
func (a inverseSSE4) swapHalves() inverseSSE4 { return inverseSSE4{a[2], a[3], a[0], a[1]} }

//go:noescape
func d3dxReciprocalSSE(value *float32)
