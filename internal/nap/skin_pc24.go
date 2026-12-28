// SPDX-License-Identifier: MIT
package nap

import (
	"math"

	"bonasusx5/internal/lsystem"
)

func skinWord(v float32, negativeExponent uint32) bool {
	word := math.Float32bits(v) & 0x7fffffff
	return word == 0 || word >= (127-negativeExponent)<<23 && word < (127+32)<<23
}

func skinVectorRange(v NIFVec3) bool {
	return skinWord(v.X, 32) && skinWord(v.Y, 32) && skinWord(v.Z, 32)
}

func skinBoneRange(scaled *[9]float32, t *lsystem.DefinitionTransform, normals bool) bool {
	for i, v := range scaled {
		if !skinWord(v, 48) || normals && !skinWord(t.Rotation[i], 48) {
			return false
		}
	}
	for _, v := range t.Translation {
		if !skinWord(v, 48) {
			return false
		}
	}
	return true
}

func skinPosition(m *[9]float32, t [3]float32, v NIFVec3, weight float32, old NIFVec3) NIFVec3 {
	x := float32(float32(m[2]*v.Z)+float32(m[1]*v.Y)) + float32(m[0]*v.X)
	y := float32(float32(m[5]*v.Z)+float32(m[4]*v.Y)) + float32(m[3]*v.X)
	z := float32(float32(m[8]*v.Z)+float32(m[7]*v.Y)) + float32(m[6]*v.X)
	return NIFVec3{
		float32(float32(x+t[0])*weight) + old.X,
		float32(float32(y+t[1])*weight) + old.Y,
		float32(float32(z+t[2])*weight) + old.Z,
	}
}

func skinNormal(m *[9]float32, v NIFVec3, weight float32, old NIFVec3) NIFVec3 {
	x := float32(float32(m[1]*v.Y)+float32(m[0]*v.X)) + float32(m[2]*v.Z)
	y := float32(float32(m[4]*v.Y)+float32(m[3]*v.X)) + float32(m[5]*v.Z)
	z := float32(float32(m[7]*v.Y)+float32(m[6]*v.X)) + float32(m[8]*v.Z)
	return NIFVec3{
		float32(x*weight) + old.X,
		float32(y*weight) + old.Y,
		float32(z*weight) + old.Z,
	}
}
