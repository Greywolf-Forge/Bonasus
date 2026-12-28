// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"math"

	"bonasusx5/internal/pc24"
)

type currentBillboardCameraAxes struct {
	forward, up, right [3]float32
}

func (s *CurrentTree) currentBillboardFaceCenter(camera NIFTransformRaw, position [3]float32) (currentBillboardCameraAxes, bool, error) {
	var axes currentBillboardCameraAxes
	x := float32(currentX87Sub(float64(camera.Translation.X), float64(position[0])))
	y := float32(currentX87Sub(float64(camera.Translation.Y), float64(position[1])))
	wideZ := currentX87Sub(float64(camera.Translation.Z), float64(position[2]))
	z := float32(wideZ)
	square := currentX87Add(currentX87Add(currentX87Mul(wideZ, float64(z)), currentX87Mul(float64(y), float64(y))), currentX87Mul(float64(x), float64(x)))
	if square < float64(math.Float32frombits(0x3a83126f)) {
		return axes, false, nil
	}
	direction, err := normalizeCurrentDirection([3]float32{x, y, z})
	if err != nil {
		return axes, false, fmt.Errorf("billboard: direction normalization: %w", err)
	}
	r := camera.Rotation
	axes = currentBillboardCameraAxes{
		forward: [3]float32{-r[0], -r[3], -r[6]},
		up:      [3]float32{r[1], r[4], r[7]},
		right:   [3]float32{r[2], r[5], r[8]},
	}
	product := func(i int) float64 { return currentX87Mul(float64(direction[i]), float64(axes.forward[i])) }
	dot := currentX87Add(currentX87Add(product(2), product(1)), product(0))
	storedDot := float32(dot)
	if !(dot < float64(math.Float32frombits(0x3f7fffef))) {
		return axes, true, nil
	}
	axis := currentPathUnitCross(direction, axes.forward)
	var angle float32
	switch {
	case !(storedDot > -1):
		if s == nil || s.effects == nil || s.effects.next.Load() < 1 {
			return axes, false, unsupportedCurrent("billboard: center alignment requires initialized rotation parameters")
		}
		angle = s.effects.ConstructionProfile().MathPi
	case !(storedDot < 1):
		angle = 0
	default:
		angle = pc24.AcosFinite32(storedDot)
	}
	rotation, err := currentPathBankRotation(axis, angle)
	if err != nil {
		return axes, false, fmt.Errorf("billboard: axis rotation: %w", err)
	}
	axes.forward = direction
	v := currentTextureMatrixVector([9]float32(rotation), NIFVec3{X: axes.up[0], Y: axes.up[1], Z: axes.up[2]})
	axes.up = [3]float32{v.X, v.Y, v.Z}
	v = currentTextureMatrixVector([9]float32(rotation), NIFVec3{X: axes.right[0], Y: axes.right[1], Z: axes.right[2]})
	axes.right = [3]float32{v.X, v.Y, v.Z}
	return axes, true, nil
}
