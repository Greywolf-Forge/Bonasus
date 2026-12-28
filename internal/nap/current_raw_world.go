// SPDX-License-Identifier: MIT
package nap

import "bonasusx5/internal/lsystem"

func updateCurrentAVWorld(dst *lsystem.DefinitionTransform, parent *lsystem.DefinitionTransform, local lsystem.DefinitionTransform) {
	if parent == nil {

		*dst = local
		return
	}
	if next, ok := lsystem.ComposeScenePC24(parent, &local); ok {
		*dst = next
		return
	}
	updateCurrentAVWorldWide(dst, parent, local)
}

func updateCurrentAVWorldWide(dst, parent *lsystem.DefinitionTransform, local lsystem.DefinitionTransform) {
	dst.Scale = float32(currentX87Mul(float64(local.Scale), float64(parent.Scale)))
	rotated := currentTextureMatrixVector(parent.Rotation, NIFVec3{X: local.Translation[0], Y: local.Translation[1], Z: local.Translation[2]})
	x := currentX87Mul(float64(parent.Scale), float64(rotated.X))

	y := float32(currentX87Mul(float64(parent.Scale), float64(rotated.Y)))
	z := float32(currentX87Mul(float64(parent.Scale), float64(rotated.Z)))
	dst.Translation[0] = float32(currentX87Add(x, float64(parent.Translation[0])))
	dst.Translation[1] = float32(currentX87Add(float64(y), float64(parent.Translation[1])))
	dst.Translation[2] = float32(currentX87Add(float64(z), float64(parent.Translation[2])))

	orders := [9][3]int{{1, 0, 2}, {0, 2, 1}, {2, 1, 0}, {1, 2, 0}, {2, 1, 0}, {2, 0, 1}, {2, 0, 1}, {2, 1, 0}, {0, 2, 1}}
	for i, order := range orders {
		row, column := i/3, i%3
		product := func(k int) float64 {
			return currentX87Mul(float64(parent.Rotation[row*3+k]), float64(local.Rotation[k*3+column]))
		}
		dst.Rotation[i] = float32(currentX87Add(currentX87Add(product(order[0]), product(order[1])), product(order[2])))
	}
}
