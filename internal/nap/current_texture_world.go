// SPDX-License-Identifier: MIT
package nap

import "bonasusx5/internal/pc24"

type currentTextureWorldResult struct {
	projection               [9]float32
	translation, planeNormal NIFVec3
	planeConstant            float32
	revision                 uint32
}

func currentTextureWorld(value NIFTextureEffect, world NIFTransformRaw, revision uint32) currentTextureWorldResult {
	var out currentTextureWorldResult
	r := world.Rotation
	switch value.Generation {
	case 2:

		out.translation = NIFVec3{X: .5, Y: .5}
		for column := 0; column < 3; column++ {
			out.projection[column] = float32(currentX87Mul(float64(r[column*3+2]), .5))
			out.projection[3+column] = float32(currentX87Mul(float64(r[column*3+1]), -.5))
		}
	default:

		transpose := [9]float32{r[0], r[3], r[6], r[1], r[4], r[7], r[2], r[5], r[8]}
		var inverse float32
		if value.Generation != 3 && value.Generation != 4 {
			inverse = float32(pc24.Div(1, float64(world.Scale)))
		}
		out.projection = currentTextureMatrixProduct(value.Projection, transpose)
		if value.Generation != 3 && value.Generation != 4 {
			for i, v := range out.projection {
				out.projection[i] = float32(currentX87Mul(float64(inverse), float64(v)))
			}
			position := currentTextureMatrixVector(out.projection, world.Translation)
			out.translation = NIFVec3{
				X: float32(currentX87Sub(float64(value.Translation.X), float64(position.X))),
				Y: float32(currentX87Sub(float64(value.Translation.Y), float64(position.Y))),
				Z: float32(currentX87Sub(float64(value.Translation.Z), float64(position.Z))),
			}
		}
	}

	out.planeNormal = currentTextureMatrixVector([9]float32(r), value.PlaneNormal)
	constant := currentX87Mul(float64(value.PlaneConstant), float64(world.Scale))
	constant = currentX87Add(constant, currentX87Mul(float64(out.planeNormal.Y), float64(world.Translation.Y)))
	constant = currentX87Add(constant, currentX87Mul(float64(out.planeNormal.Z), float64(world.Translation.Z)))
	constant = currentX87Add(constant, currentX87Mul(float64(out.planeNormal.X), float64(world.Translation.X)))
	out.planeConstant, out.revision = float32(constant), revision+1
	return out
}

func currentTextureMatrixProduct(a, b [9]float32) (out [9]float32) {
	orders := [9][3]int{{1, 0, 2}, {2, 0, 1}, {2, 0, 1}, {2, 1, 0}, {2, 1, 0}, {2, 1, 0}, {2, 0, 1}, {0, 2, 1}, {0, 2, 1}}
	for i, order := range orders {
		row, column := i/3, i%3
		product := func(k int) float64 { return currentX87Mul(float64(a[row*3+k]), float64(b[k*3+column])) }
		out[i] = float32(currentX87Add(currentX87Add(product(order[0]), product(order[1])), product(order[2])))
	}
	return out
}

func currentTextureMatrixVector(m [9]float32, v NIFVec3) NIFVec3 {
	component := func(row int, first, second, third int) float32 {
		values := [3]float32{v.X, v.Y, v.Z}
		product := func(k int) float64 { return currentX87Mul(float64(m[row*3+k]), float64(values[k])) }
		return float32(currentX87Add(currentX87Add(product(first), product(second)), product(third)))
	}
	return NIFVec3{component(0, 2, 1, 0), component(1, 2, 0, 1), component(2, 2, 0, 1)}
}
