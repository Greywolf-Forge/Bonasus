// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/particlemath"
	"bonasusx5/internal/pc24"
	"errors"
	"math"
)

func TextureTransformRows(t NIFTextureTransformRaw) (NIFVec3, NIFVec3, error) {
	if t.Method > 1 {
		return NIFVec3{}, NIFVec3{}, errors.New("unsupported spatial texture transform")
	}
	for _, x := range []float32{t.Scale.X, t.Scale.Y, t.Offset.X, t.Offset.Y, t.Origin.X, t.Origin.Y, t.Rotation} {
		if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
			return NIFVec3{}, NIFVec3{}, errors.New("nonfinite spatial texture transform")
		}
	}

	sin, cos := t.Rotation, t.Rotation
	if math.Abs(float64(t.Rotation)) < 0x1p63 {
		sin, cos = particlemath.SinCos(t.Rotation)
	}
	s, c := float64(sin), float64(cos)
	sx, sy := float64(t.Scale.X), float64(t.Scale.Y)
	ox, oy := float64(t.Origin.X), float64(t.Origin.Y)
	dy := pc24.Sub(float64(t.Offset.Y), oy)
	r0 := NIFVec3{X: float32(pc24.Mul(c, sx))}
	r1 := NIFVec3{Y: float32(pc24.Mul(c, sy))}
	if t.Method == 1 {
		dx := float64(float32(pc24.Sub(-ox, float64(t.Offset.X))))
		r0.Y = float32(pc24.Mul(s, sx))
		r1.X = float32(-pc24.Mul(s, sy))
		r0.Z = float32(pc24.Add(pc24.Mul(pc24.Add(pc24.Mul(dx, c), pc24.Mul(dy, s)), sx), ox))
		r1.Z = float32(pc24.Add(pc24.Mul(pc24.Sub(pc24.Mul(c, dy), pc24.Mul(dx, s)), sy), oy))
	} else {
		dx := pc24.Sub(float64(t.Offset.X), ox)
		r0.Y = float32(-pc24.Mul(s, sy))
		r1.X = float32(pc24.Mul(s, sx))
		r0.Z = float32(pc24.Add(pc24.Add(-pc24.Mul(dy, s), pc24.Mul(float64(float32(dx)), c)), ox))
		r1.Z = float32(pc24.Add(pc24.Add(pc24.Mul(dx, s), pc24.Mul(dy, c)), oy))
	}
	for _, component := range [6]float32{r0.X, r0.Y, r0.Z, r1.X, r1.Y, r1.Z} {
		if math.Float32bits(component)&0x7f800000 == 0x7f800000 {
			return NIFVec3{}, NIFVec3{}, errors.New("nonfinite sampled spatial texture transform")
		}
	}
	return r0, r1, nil
}
