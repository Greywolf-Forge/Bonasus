// SPDX-License-Identifier: MIT
package citylayout

import (
	"errors"
	"math"
	"slices"

	"bonasusx5/internal/lsystem"
)

type wallSite struct {
	*lsystem.CityWallOutline
	origin    xy
	rotation  [4]float32
	height    func(xy, bool) (float32, error)
	nearRiver func(xy, float32) bool
}
type xy = [2]float32

func (s *wallSite) orient(r [9]float32) {
	s.rotation = [4]float32{1, 0, 0, 1}
	d := length(xy{r[0], r[3]})
	if d > .001 && d <= 1000 {
		s.rotation = [4]float32{r[0] / d, r[1] / d, r[3] / d, r[4] / d}
	}
}

func (s *wallSite) rotate(p xy, inverse bool) xy {
	d := sub(p, s.origin)
	r := s.rotation
	if inverse {
		r[1], r[2] = r[2], r[1]
	}
	return xy{s.origin[0] + r[0]*d[0] + r[1]*d[1], s.origin[1] + r[2]*d[0] + r[3]*d[1]}
}

func add(a, b xy) xy             { return xy{a[0] + b[0], a[1] + b[1]} }
func sub(a, b xy) xy             { return xy{a[0] - b[0], a[1] - b[1]} }
func mul(a xy, k float32) xy     { return xy{a[0] * k, a[1] * k} }
func dot(a, b xy) float32        { return float32(a[0]*b[0]) + float32(a[1]*b[1]) }
func det(a, b xy) float32        { return float32(a[0]*b[1]) - float32(a[1]*b[0]) }
func cross(a, b, c xy) float32   { return det(sub(b, a), sub(c, b)) }
func length(a xy) float32        { return float32(math.Sqrt(float64(dot(a, a)))) }
func distance(a, b xy) float32   { return length(sub(b, a)) }
func lerp(a, b xy, t float32) xy { return add(a, mul(sub(b, a), t)) }
func projection(p, a, b xy) float32 {
	d := sub(b, a)
	if den := dot(d, d); den > 0 {
		return max(0, min(1, dot(sub(p, a), d)/den))
	}
	return 0
}
func segmentDistance(p, a, b xy) float32 { return distance(p, lerp(a, b, projection(p, a, b))) }
func turn(a, b, c xy) float32 {
	u, v := sub(b, a), sub(c, b)
	return float32(math.Atan2(math.Abs(float64(det(u, v))), float64(dot(u, v))) * 57.29577951)
}
func corner(a, b, c xy) float32 { return 180 - turn(a, b, c) }
func winding(r []xy) float32 {
	var area float32
	for i, a := range r {
		area += det(a, r[(i+1)%len(r)])
	}
	if area < 0 {
		return -1
	}
	return 1
}

func (s *wallSite) elevation(p xy, clamp bool) (float32, error) {
	z, err := s.height(s.rotate(p, false), clamp)
	if err == nil && !(z >= -math.MaxFloat32 && z <= math.MaxFloat32) {
		err = errors.New("nonfinite wall terrain sample")
	}
	return z, err
}

func (s *wallSite) dry(p xy) (float32, bool, error) {
	raw, err := s.elevation(p, false)
	if err != nil {
		return 0, false, err
	}
	clamped, err := s.elevation(p, true)
	return raw, clamped <= raw+.01, err
}

func sampleCount(a, b xy, step float32) (int, error) {
	n := distance(a, b) / step
	if !(step > 0 && n >= 0 && float64(n) < math.MaxInt32) {
		return 0, errors.New("wall sample count outside SDK range")
	}
	return int(n), nil
}

func (s *wallSite) onLand(a, b xy, step float32) (bool, error) {
	left, err := s.elevation(a, false)
	if err != nil {
		return false, err
	}
	right, err := s.elevation(b, false)
	if err != nil {
		return false, err
	}
	count, err := sampleCount(a, b, step)
	if err != nil {
		return false, err
	}
	n := max(2, count+1)
	for k := 1; k < n; k++ {
		z, dry, err := s.dry(lerp(a, b, float32(k)/float32(n)))
		if err != nil || !dry || min(left, right)-z > s.MaxDip {
			return false, err
		}
	}
	return true, nil
}

func chordClear(r []xy, i int) bool {
	n := len(r)
	prev, next := (i+n-1)%n, (i+1)%n
	a, b, c := r[prev], r[i], r[next]
	sign := float32(1)
	if cross(a, b, c) < 0 {
		sign = -1
	}
	for j, p := range r {
		if j != i && j != prev && j != next && sign*cross(a, b, p) >= 0 && sign*cross(b, c, p) >= 0 && sign*cross(c, a, p) >= 0 {
			return false
		}
	}
	return true
}

type smoothingPass int

const (
	fillNotches smoothingPass = iota
	straighten
	shortEdges
)

func (s *wallSite) smooth(r []xy) ([]xy, error) {
	sign := winding(r)
	refused := make(map[[2]xy]bool)
	for pass := fillNotches; pass <= shortEdges; pass++ {
		for len(r) > 3 {
			n := len(r)
			best, price := -1, float32(1e30)
			if pass == straighten {
				price = s.MinAngle
			}
			consider := func(i int) {
				a, b, c := r[(i+n-1)%n], r[i], r[(i+1)%n]
				if refused[[2]xy{a, c}] {
					return
				}
				reflex := sign*cross(a, b, c) < 0
				if pass == fillNotches && !reflex {
					return
				}
				d := segmentDistance(b, a, c)
				cost := d
				if pass == straighten {
					cost = turn(a, b, c)
				}
				if cost >= price {
					return
				}
				if reflex {
					if d > s.Cell*s.Tolerance {
						if pass != fillNotches {
							return
						}
						deg := corner(a, b, c)
						if deg >= s.MinCornerAngle && (deg >= s.MinIndentAngle || d > s.Cell*s.MaxIndentDepth) {
							return
						}
					}
					if !chordClear(r, i) {
						return
					}
				} else if d > s.Cell/6 {
					return
				}
				best, price = i, cost
			}
			for i := range r {
				if pass != shortEdges {
					consider(i)
					continue
				}
				j := (i + 1) % n
				if distance(r[i], r[j]) < s.MinEdge*s.Cell {
					consider(i)
					consider(j)
				}
			}
			if best < 0 {
				break
			}
			a, b, c := r[(best+n-1)%n], r[best], r[(best+1)%n]
			z, d := r[(best+n-2)%n], r[(best+2)%n]

			ca, cc := corner(z, a, c), corner(a, c, d)
			sharp := ca < s.MinCornerAngle && ca < corner(z, a, b) && sign*cross(z, a, c) > 0 ||
				cc < s.MinCornerAngle && cc < corner(b, c, d) && sign*cross(a, c, d) > 0
			if !sharp && sign*cross(a, b, c) < 0 {
				valid, err := s.onLand(a, c, s.Cell/3)
				if err != nil {
					return nil, err
				}
				if !valid {
					refused[[2]xy{a, c}] = true
					continue
				}
			}
			if sharp {
				refused[[2]xy{a, c}] = true
				continue
			}
			r = slices.Delete(r, best, best+1)
		}
	}
	return r, nil
}
