// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/pc24"
)

func currentCameraWorldToClip(rotation NIFMatrix3Raw, position NIFVec3, frustum [6]float32, orthographic bool) [16]float32 {
	r := rotation
	dot := func(column int) float64 {
		z := pc24.Mul(float64(position.Z), float64(r[6+column]))
		y := pc24.Mul(float64(position.Y), float64(r[3+column]))
		x := pc24.Mul(float64(position.X), float64(r[column]))
		return -currentX87Add(currentX87Add(z, y), x)
	}
	rightDot := float64(float32(dot(2)))
	upDot := float64(float32(dot(1)))
	directionDot := dot(0)
	left, right := float64(frustum[0]), float64(frustum[1])
	top, bottom := float64(frustum[2]), float64(frustum[3])
	near, far := float64(frustum[4]), float64(frustum[5])
	sumLR := float64(float32(currentX87Add(left, right)))
	sumTB := currentX87Add(top, bottom)
	invX := float64(float32(pc24.Div(1, pc24.Sub(right, left))))
	invY := float64(float32(pc24.Div(1, pc24.Sub(top, bottom))))
	invZ := float64(float32(pc24.Div(1, pc24.Sub(far, near))))
	xScale := currentX87Add(invX, invX)
	var out [16]float32
	if orthographic {
		yScale := currentX87Add(invY, invY)
		for row := 0; row < 3; row++ {
			out[row] = float32(pc24.Mul(float64(r[row*3+2]), xScale))
			out[4+row] = float32(pc24.Mul(float64(r[row*3+1]), yScale))
			out[8+row] = float32(pc24.Mul(float64(r[row*3]), invZ))
		}

		out[3] = float32(currentX87Add(pc24.Mul(invX, sumLR), pc24.Mul(xScale, rightDot)))
		out[7] = float32(currentX87Add(pc24.Mul(invY, sumTB), pc24.Mul(yScale, upDot)))
		out[11] = float32(currentX87Add(-pc24.Mul(invZ, near), pc24.Mul(invZ, directionDot)))
		out[15] = 1
		return out
	}
	xOffset := -pc24.Mul(invX, sumLR)
	yScale := float64(float32(currentX87Add(invY, invY)))
	yOffset := float64(float32(-pc24.Mul(invY, sumTB)))
	zScale := float64(float32(pc24.Mul(invZ, far)))
	for row := 0; row < 3; row++ {
		direction, up, right := float64(r[row*3]), float64(r[row*3+1]), float64(r[row*3+2])
		out[row] = float32(currentX87Add(pc24.Mul(direction, xOffset), pc24.Mul(xScale, right)))
		out[4+row] = float32(currentX87Add(pc24.Mul(yOffset, direction), pc24.Mul(yScale, up)))
		out[8+row] = float32(pc24.Mul(zScale, direction))
		out[12+row] = r[row*3]
	}
	out[3] = float32(currentX87Add(pc24.Mul(xOffset, directionDot), pc24.Mul(xScale, rightDot)))
	out[7] = float32(currentX87Add(pc24.Mul(yOffset, directionDot), pc24.Mul(yScale, upDot)))
	out[11] = float32(currentX87Add(-pc24.Mul(zScale, near), pc24.Mul(zScale, directionDot)))
	out[15] = float32(directionDot)
	return out
}
