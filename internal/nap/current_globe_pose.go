// SPDX-License-Identifier: MIT
package nap

import "errors"

type GlobePose struct {
	Surface *GlobeSurface
	Focus   [3]float32
	Basis   [9]float32
}

func (s *GlobeSurface) Pose(x, y float32) (GlobePose, error) {
	if s == nil || s.grid.data == nil || !globeFinite(x) || !globeFinite(y) {
		return GlobePose{}, errors.New("globe pose lacks a surface or focus")
	}
	xy, e := globeNormalized([2]float32{x, y}, s.Width, s.Height, s.Width, s.Height, s.WrapX, s.WrapY)
	if e != nil {
		return GlobePose{}, e
	}
	point, e := s.grid.sample(xy)
	if e != nil {
		return GlobePose{}, e
	}
	return GlobePose{Surface: s, Focus: point, Basis: s.grid.basis(xy, 0, s.WrapY)}, nil
}

func globeTransposeVector(m globeMatrix, v globeVec) globeVec {
	return globeVec{v[0]*m[0] + v[1]*m[3] + v[2]*m[6], v[0]*m[1] + v[1]*m[4] + v[2]*m[7], v[0]*m[2] + v[1]*m[5] + v[2]*m[8]}
}

func (v GlobePose) Direction(p NIFVec3) [3]float32 {
	return globeTransposeVector(v.Basis, globeVecOf(p))
}

func (v GlobePose) Relative(p NIFVec3, copy int, cap bool) [3]float32 {
	s := v.Surface
	if cap {
		p.X += s.Width * .5
		p.Y += s.Height * .5
	}
	q := globeVecOf(p)
	if copy != 0 {
		edge := s.grid.edgeX
		if s.WrapY {
			edge = s.grid.edgeY
		}
		if copy > 0 {
			q = globeMatrixVector(s.grid.wrapRotation, q)
			for i := range q {
				q[i] += edge[i]
			}
		} else {
			for i := range q {
				q[i] -= edge[i]
			}
			q = globeTransposeVector(s.grid.wrapRotation, q)
		}
	}
	for i := range q {
		q[i] -= v.Focus[i]
	}
	return globeTransposeVector(v.Basis, q)
}

func (v GlobePose) Normal(n NIFVec3, copy int) [3]float32 {
	q := globeVecOf(n)
	if copy > 0 {
		q = globeMatrixVector(v.Surface.grid.wrapRotation, q)
	} else if copy < 0 {
		q = globeTransposeVector(v.Surface.grid.wrapRotation, q)
	}
	return globeTransposeVector(v.Basis, q)
}
