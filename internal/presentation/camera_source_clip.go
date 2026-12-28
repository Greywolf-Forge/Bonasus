// SPDX-License-Identifier: MIT
package presentation

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"math"
)

func cameraSourceClip(current, desired *cameraSourceBank, mode func() uint32, maximum *float32,
	inverseGlobeFirst func() (float64, error), readFarHeight, readRatio func() (float32, error)) error {
	first, err := inverseGlobeFirst()
	if err != nil {
		return err
	}
	fixed := mode() != 0 || !(first > float64(current.Zoom)) || desired.Flags[cameraSourceOrthographic] != 0
	if !current.frustumKnown {
		return &nap.UnsupportedCurrent{Operation: "camera frustum: clipping frustum is uninitialized"}
	}
	if fixed {
		m := float64(*maximum)
		current.Frustum[4] = 10
		current.Frustum[5] = float32(pc24.Add(m, m))
		return nil
	}
	eye, matrix, planes, ortho := current.Eye, current.Matrix, current.Frustum, current.Orthographic
	padding, paddingKnown := current.FrustumPadding, current.paddingKnown
	f := func(v float32) float64 { return float64(v) }
	s := func(v float64) float64 { return float64(float32(v)) }
	forward := [3]float64{f(matrix[0]), f(matrix[3]), f(matrix[6])}
	up := [3]float64{f(matrix[1]), f(matrix[4]), f(matrix[7])}
	right := [3]float64{f(matrix[2]), f(matrix[5]), f(matrix[8])}
	var rays [4][3]float64
	for vi := 0; vi < 2; vi++ {
		v := f(planes[2+vi])
		ux, uy, uz := s(pc24.Mul(up[0], v)), pc24.Mul(up[1], v), pc24.Mul(up[2], v)
		ix, iy := s(pc24.Add(forward[0], ux)), s(pc24.Add(forward[1], uy))
		for hi := 0; hi < 2; hi++ {
			h := f(planes[hi])
			z := uz
			if hi != 0 {
				z = s(z)
			}
			iz := pc24.Add(forward[2], z)
			rays[vi*2+hi] = [3]float64{
				s(pc24.Add(ix, s(pc24.Mul(right[0], h)))),
				s(pc24.Add(iy, s(pc24.Mul(right[1], h)))),
				s(pc24.Add(iz, s(pc24.Mul(right[2], h)))),
			}
		}
	}
	height, err := readFarHeight()
	if err != nil {
		return err
	}
	var projected, stored [4]float64
	for i, ray := range rays {
		if ray[2] == 0 {
			return &nap.UnsupportedCurrent{Operation: "camera frustum: clip ray is parallel to the height plane"}
		}
		t := pc24.Div(pc24.Sub(f(height), f(eye[2])), ray[2])
		hit := [3]float64{
			s(pc24.Add(pc24.Mul(t, ray[0]), f(eye[0]))),
			s(pc24.Add(s(pc24.Mul(t, ray[1])), f(eye[1]))),
			s(pc24.Add(s(pc24.Mul(t, ray[2])), f(eye[2]))),
		}
		x := pc24.Mul(pc24.Sub(hit[0], f(eye[0])), forward[0])
		y := pc24.Mul(pc24.Sub(hit[1], f(eye[1])), forward[1])
		z := pc24.Mul(pc24.Sub(hit[2], f(eye[2])), forward[2])
		projected[i] = math.Abs(pc24.Add(pc24.Add(x, y), z))
		stored[i] = s(projected[i])
	}
	far := stored[0]
	if projected[0] <= stored[1] {
		far = stored[1]
	}
	if far < stored[2] {
		far = stored[2]
	}
	if far < stored[3] {
		far = stored[3]
	}

	capWide := math.Abs(pc24.Mul(float64(current.Eye[2]), float64(math.Float32frombits(0x3e4ccccd))))
	capNear := s(capWide)
	if capWide < 10 {
		capNear = 10
	}
	ratio, err := readRatio()
	if err != nil {
		return err
	}
	if !(ratio > 0) || math.IsInf(float64(ratio), 0) {
		return &nap.UnsupportedCurrent{Operation: "camera frustum: unsupported clipping ratio"}
	}
	quotient := pc24.Div(far, float64(ratio))
	planes[4], planes[5] = float32(quotient), float32(far)
	if quotient > capNear {
		planes[4] = float32(capNear)
		planes[5] = float32(pc24.Mul(float64(ratio), capNear))
	}

	current.Frustum, current.Orthographic = planes, ortho
	current.FrustumPadding, current.paddingKnown = padding, paddingKnown
	current.frustumKnown = true
	return nil
}
