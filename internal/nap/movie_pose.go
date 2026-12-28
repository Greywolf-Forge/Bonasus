// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

type RigPose struct {
	Position NIFVec3
	Rotation [4]float32
}

func (c CinematicCamera) At(t float32) (RigPose, error) {
	if !finite32(t) || t < c.Start || t > c.Stop {
		return RigPose{}, errors.New("camera sample outside authored interval")
	}
	a := NIFVec3{channel(c.Position, t, 0), channel(c.Position, t, 1), channel(c.Position, t, 2)}
	q := lookAtZ24(a, c.AimAt)
	for _, v := range q {
		if !finite32(v) {
			return RigPose{}, errors.New("nonfinite movie camera basis")
		}
	}
	return RigPose{a, q}, nil
}

func lookAtZ24(p, aim NIFVec3) [4]float32 {
	q, err := lookAt24(p, aim, nil, 4)
	if err != nil {
		nan := float32(math.NaN())
		return [4]float32{nan, nan, nan, nan}
	}
	return q
}

func matrix24(q [4]float32) NIFMatrix3Raw {
	w, x, y, z := float64(q[0]), float64(q[1]), float64(q[2]), float64(q[3])
	mul, add, sub := pc24.Mul, pc24.Add, pc24.Sub
	store := func(v float64) float64 { return float64(float32(v)) }
	x2, y2, z2 := add(x, x), add(y, y), store(add(z, z))
	wx, wy, wz := store(mul(x2, w)), store(mul(y2, w)), store(mul(z2, w))
	xx, xy, xz := store(mul(x2, x)), store(mul(y2, x)), store(mul(z2, x))
	yy, yz, zz := mul(y2, y), mul(z2, y), mul(z2, z)
	return NIFMatrix3Raw{
		float32(sub(1, add(zz, yy))), float32(sub(xy, wz)), float32(add(xz, wy)),
		float32(add(xy, wz)), float32(sub(1, add(zz, xx))), float32(sub(yz, wx)),
		float32(sub(xz, wy)), float32(add(wx, yz)), float32(sub(1, add(yy, xx))),
	}
}

type MovieView struct {
	Origin, Forward, Up, Right NIFVec3
	VerticalFOV, Near, Far     float32
}

func (c CinematicCamera) View(t float32, width, height int32) (MovieView, error) {
	v, e := c.At(t)
	if e != nil {
		return MovieView{}, e
	}
	if width <= 0 || height <= 0 || c.Lens.Orthographic || c.Lens.Viewport != [4]float32{0, 1, 1, 0} {
		return MovieView{}, errors.New("unsupported camera viewport")
	}
	parent := matrix(&NIFTransformRaw{Translation: v.Position, Rotation: matrix24(v.Rotation), Scale: 1})
	world := parent.compose(matrix(&c.Child))
	s := c.Lens.Frustum
	if s[1] <= s[0] || s[2] <= s[3] || s[4] <= 0 || s[5] <= s[4] {
		return MovieView{}, errors.New("invalid movie frustum")
	}

	diagonal := float32(math.Hypot(float64(s[1]-s[0]), float64(s[2]-s[3])) * .5)
	top := float64(diagonal) / math.Hypot(1, float64(width)/float64(height))
	return viewFromWorld(world, top, s), nil
}
func viewFromWorld(world affine, top float64, s [6]float32) MovieView {
	vec := func(i int) NIFVec3 {
		return NIFVec3{float32(world.basis[i]), float32(world.basis[i+3]), float32(world.basis[i+6])}
	}
	return MovieView{Origin: NIFVec3{float32(world.t[0]), float32(world.t[1]), float32(world.t[2])}, Forward: vec(0), Up: vec(1), Right: vec(2), VerticalFOV: float32(2 * math.Atan(top) * 180 / math.Pi), Near: s[4], Far: s[5]}
}
