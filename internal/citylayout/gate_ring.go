// SPDX-License-Identifier: MIT
package citylayout

import (
	"errors"
	"math"
	"sort"
)

type gateRing struct {
	*wallSite
	vertices, moved                        []xy
	arc                                    []float32
	sign, perimeter, half, margin, cosSkew float32
}

func div(v xy, n float32) xy { return xy{v[0] / n, v[1] / n} }
func abs(x float32) float32  { return float32(math.Abs(float64(x))) }
func right(v xy) xy          { return xy{v[1], -v[0]} }
func midpoint(a, b xy) xy    { return mul(add(a, b), .5) }
func along(a, b xy) xy {
	if dot(a, b) < 0 {
		return mul(a, -1)
	}
	return a
}

func (s *wallSite) measure(r []xy) (*gateRing, error) {
	g := &gateRing{wallSite: s, vertices: r, arc: make([]float32, len(r)+1), moved: make([]xy, len(r)),
		sign: winding(r), half: .5 * s.GateWidth * s.Cell, margin: .25 * s.Cell, cosSkew: float32(math.Cos(float64(s.MaxSkew) * .01745329252))}
	for i, p := range r {
		a, b := r[(i+len(r)-1)%len(r)], r[(i+1)%len(r)]
		g.arc[i+1] = g.arc[i] + distance(p, b)
		g.moved[i], _ = g.miter(a, p, b, .0001)
	}
	g.perimeter = g.arc[len(r)]
	if !(g.perimeter >= 0 && g.perimeter <= math.MaxFloat32 && g.half > 0 && g.half <= math.MaxFloat32 && s.Cell > 0) {
		return nil, errors.New("invalid gate width or perimeter")
	}
	return g, nil
}

func (g *gateRing) miter(a, b, c xy, eps float32) (xy, bool) {
	u, v := sub(b, a), sub(c, b)
	m, n := length(u), length(v)
	if m < eps || n < eps {
		return b, false
	}
	u, v = div(mul(right(u), g.sign), m), div(mul(right(v), g.sign), n)
	scale := max(.1, 1+u[0]*v[0]+u[1]*v[1])
	return add(b, div(mul(add(u, v), g.OffsetComp), scale)), true
}

func inside(r []xy, p xy) bool {
	in := false
	b := r[len(r)-1]
	for _, a := range r {
		if (a[1] > p[1]) != (b[1] > p[1]) && p[0] < a[0]+(p[1]-a[1])*(b[0]-a[0])/(b[1]-a[1]) {
			in = !in
		}
		b = a
	}
	return in
}
func (g *gateRing) crosses(p, q xy) bool {
	for i, a := range g.vertices {
		b := g.vertices[(i+1)%len(g.vertices)]
		u, v := cross(p, q, a), cross(p, q, b)
		x, y := cross(a, b, p), cross(a, b, q)
		if abs(u) >= .05 && abs(v) >= .05 && abs(x) >= .05 && abs(y) >= .05 && u*v < 0 && x*y < 0 {
			return true
		}
	}
	return false
}

func (g *gateRing) wrap(s float32) float32 {
	if s < 0 || s >= g.perimeter {
		if abs(s) > g.perimeter*2 {
			s = float32(math.Mod(float64(s), float64(g.perimeter)))
		}
		for s < 0 {
			s += g.perimeter
		}
		for s >= g.perimeter {
			s -= g.perimeter
		}
	}
	return s
}

func (g *gateRing) delta(s float32) float32 {
	h := .5 * g.perimeter
	if abs(s) > g.perimeter*2 {
		s = float32(math.Mod(float64(s), float64(g.perimeter)))
	}
	for s > h {
		s -= g.perimeter
	}
	for s < -h {
		s += g.perimeter
	}
	return s
}
func (g *gateRing) upper(s float32) int {
	return sort.Search(len(g.vertices), func(i int) bool { return g.arc[i] > s })
}
func (g *gateRing) point(s float32) xy {
	s = g.wrap(s)
	i := max(0, g.upper(s)-1)
	seg := g.arc[i+1] - g.arc[i]
	if seg <= 0 {
		return g.vertices[i]
	}
	return lerp(g.vertices[i], g.vertices[(i+1)%len(g.vertices)], (s-g.arc[i])/seg)
}

type gateFoot struct {
	point xy
	arc   float32
}

func (g *gateRing) snap(foot gateFoot, backward bool) gateFoot {
	out, best := foot, .5*g.Cell
	for i, p := range g.vertices {
		d := g.delta(g.arc[i] - foot.arc)
		dist := d
		if backward {
			dist = -d
		}
		if dist >= 0 && dist <= best {
			best, out = dist, gateFoot{p, foot.arc + d}
		}
	}
	return out
}

func (g *gateRing) foot(p, dir xy, limit float32) (gateFoot, bool) {
	best, nearest := limit, float32(math.MaxFloat32)
	var ray, near gateFoot
	for i, a := range g.vertices {
		b := g.vertices[(i+1)%len(g.vertices)]
		edge := sub(b, a)
		hit := func(u float32) gateFoot { return gateFoot{lerp(a, b, u), g.arc[i] + u*(g.arc[i+1]-g.arc[i])} }
		if den := det(dir, edge); abs(den) >= 1e-6 {
			f := sub(a, p)
			t, u := det(f, edge)/den, det(f, dir)/den
			if t > .001 && t < best && u >= 0 && u <= 1 {
				ray, best = hit(u), t
			}
		}
		if best < limit {
			continue
		}
		var u float32
		if dot(edge, edge) > 1e-8 {
			u = projection(p, a, b)
		}
		q := hit(u)
		if d := distance(q.point, p); d < nearest {
			near, nearest = q, d
		}
	}
	if best < limit {
		return ray, true
	}
	return near, nearest <= limit
}

func (g *gateRing) gateLand(seq []xy) (bool, error) {
	for i, p := range seq {
		_, dry, err := g.dry(p)
		if err != nil || !dry || g.nearRiver(g.rotate(p, false), g.RiverClearance) {
			return false, err
		}
		if i == 0 {
			continue
		}
		a := seq[i-1]
		ok, err := g.onLand(a, p, g.margin)
		if err != nil || !ok {
			return false, err
		}
		n, err := sampleCount(a, p, g.margin)
		if err != nil {
			return false, err
		}
		for k := 1; k < n; k++ {
			at := lerp(a, p, float32(k)/float32(n))
			if g.nearRiver(g.rotate(at, false), g.RiverClearance) {
				return false, nil
			}
		}
	}
	return true, nil
}
