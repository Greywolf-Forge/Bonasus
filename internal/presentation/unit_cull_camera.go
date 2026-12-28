// SPDX-License-Identifier: MIT
package presentation

import "bonasusx5/internal/nap"

func (frame WorldFrame) CurrentShaderDrawCamera() (out nap.CurrentShaderDrawCamera) {
	for row := range 3 {
		out.Eye[row] = float32(frame.Eye[row])
	}
	for column, vector := range [3][3]float64{frame.Forward, frame.Up, frame.Right} {
		for row := range 3 {
			out.Basis[3*row+column] = float32(vector[row])
		}
	}
	out.Frustum = [6]float32{float32(frame.Left), float32(frame.RightEdge), float32(frame.Top), float32(frame.Bottom), float32(frame.Near), float32(frame.Far)}
	out.PerspectiveKnown, out.Perspective = true, !frame.Orthographic
	return out
}
