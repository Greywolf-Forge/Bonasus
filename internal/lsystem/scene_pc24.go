// SPDX-License-Identifier: MIT
package lsystem

import (
	"math"

	"bonasusx5/internal/silvestris"
)

func ComposeScenePC24(parent, local *DefinitionTransform) (DefinitionTransform, bool) {
	return composeOrderedPC24(parent, local, true)
}

func composeOrderedPC24(parent, local *DefinitionTransform, scene bool) (DefinitionTransform, bool) {
	if !silvestris.X2() || !sceneRange(parent) || !sceneRange(local) {
		return DefinitionTransform{}, false
	}
	m, b := &parent.Rotation, &local.Rotation
	var out DefinitionTransform
	out.Scale = float32(local.Scale * parent.Scale)

	dot := func(r, col, x, y, z int) float32 {
		a := float32(m[r+x] * b[x*3+col])
		c := float32(m[r+y] * b[y*3+col])
		d := float32(m[r+z] * b[z*3+col])
		return float32(a+c) + d
	}
	if scene {
		out.Rotation = [9]float32{
			dot(0, 0, 1, 0, 2), dot(0, 1, 0, 2, 1), dot(0, 2, 2, 1, 0),
			dot(3, 0, 1, 2, 0), dot(3, 1, 2, 1, 0), dot(3, 2, 2, 0, 1),
			dot(6, 0, 2, 0, 1), dot(6, 1, 2, 1, 0), dot(6, 2, 0, 2, 1),
		}
	} else {
		out.Rotation = [9]float32{
			dot(0, 0, 1, 0, 2), dot(0, 1, 2, 0, 1), dot(0, 2, 2, 0, 1),
			dot(3, 0, 2, 1, 0), dot(3, 1, 2, 1, 0), dot(3, 2, 2, 1, 0),
			dot(6, 0, 2, 0, 1), dot(6, 1, 0, 2, 1), dot(6, 2, 0, 2, 1),
		}
	}
	for i := range 3 {
		a := float32(m[i*3+2] * local.Translation[2])
		b := float32(m[i*3] * local.Translation[0])
		c := float32(m[i*3+1] * local.Translation[1])
		if i == 0 {
			b, c = c, b
		}
		rotated := float32(float32(a+b) + c)
		out.Translation[i] = float32(parent.Scale*rotated) + parent.Translation[i]
	}
	return out, true
}

var sceneOrders = [9][3]int{{1, 0, 2}, {0, 2, 1}, {2, 1, 0}, {1, 2, 0}, {2, 1, 0}, {2, 0, 1}, {2, 0, 1}, {2, 1, 0}, {0, 2, 1}}

func sceneWord(v float32, minExponent uint32) bool {
	bits := math.Float32bits(v) & 0x7fffffff
	return bits == 0 || bits >= minExponent<<23 && bits < 144<<23
}
func sceneRange(t *DefinitionTransform) bool {
	for _, v := range t.Rotation {
		if !sceneWord(v, 127-50) {
			return false
		}
	}
	for _, v := range t.Translation {
		if !sceneWord(v, 127-32) {
			return false
		}
	}
	return sceneWord(t.Scale, 127-20)
}

var instanceOrders = [9][3]int{
	{1, 0, 2}, {2, 0, 1}, {2, 0, 1},
	{2, 1, 0}, {2, 1, 0}, {2, 1, 0},
	{2, 0, 1}, {0, 2, 1}, {0, 2, 1},
}
