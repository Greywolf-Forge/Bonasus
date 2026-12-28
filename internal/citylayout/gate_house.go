// SPDX-License-Identifier: MIT
package citylayout

import (
	"errors"
	"math"
)

type wallGate struct {
	Center xy
	Inline bool
}

type gateCut struct {
	start, end          float32
	a, b                xy
	withA, withB, house bool
	towers, centers     []xy
	cross               xy
	square              float32
}

func (c gateCut) path() []xy {
	p := make([]xy, 0, len(c.towers)+2)
	if c.withA {
		p = append(p, c.a)
	}
	p = append(p, c.towers...)
	if c.withB {
		p = append(p, c.b)
	}
	return p
}

func (g *gateRing) sharpest(c gateCut, path []xy) float32 {
	before := g.point(c.start - .5*g.Cell)
	after := g.point(c.end + .5*g.Cell)
	angle := float32(180)
	for i, p := range path {
		next := after
		if i+1 < len(path) {
			next = path[i+1]
		}
		angle = min(angle, corner(before, p, next))
		before = p
	}
	return angle
}

func (g *gateRing) folds(c gateCut, path []xy) bool {
	r := g.vertices
	n := len(r)
	if len(path) == 0 || n < 4 {
		return true
	}
	before := max(0, g.upper(g.wrap(c.start))-1)
	if distance(r[before], path[0]) < .05 {
		before = (before + n - 1) % n
	}
	after := g.upper(g.wrap(c.end)) % n
	if distance(r[after], path[len(path)-1]) < .05 {
		after = (after + 1) % n
	}
	points := make([]xy, 0, len(path)+4)
	points = append(points, r[(before+n-1)%n], r[before])
	points = append(points, path...)
	points = append(points, r[after], r[(after+1)%n])

	var prior xy
	for i := 1; i+1 < len(points); i++ {
		q, ok := g.miter(points[i-1], points[i], points[i+1], .001)
		if !ok {
			return true
		}
		if i > 1 {
			edge := sub(points[i], points[i-1])
			if dot(sub(q, prior), edge)/length(edge) <= 0 {
				return true
			}
		}
		prior = q
	}
	return false
}

func (g *gateRing) checkHouse(c gateCut) (bool, error) {
	path := c.path()
	if g.sharpest(c, path) < g.MinCornerAngle {
		return false, nil
	}
	dry, err := g.gateLand(path)
	return dry && !g.folds(c, path), err
}

func (g *gateRing) widths(a, left, right, b xy) xy {
	out := xy{}
	for i, row := range [2][3]xy{{a, left, right}, {left, right, b}} {
		p, q, r := row[0], row[1], row[2]
		angle := min(150, turn(p, q, r))
		growth := g.OffsetComp * float32(math.Tan(float64(angle)*.5*.01745329252))
		if g.sign*cross(p, q, r) <= 0 {
			growth = -growth
		}
		out[i] = max(.1*g.half, min(2*g.half, g.half-growth))
	}
	return out
}

func (g *gateRing) towerPair(center, axis, width xy) (xy, xy) {
	return sub(center, mul(axis, width[0])), add(center, mul(axis, width[1]))
}

func (g *gateRing) cornerHouse(want float32, base, dir xy) (gateCut, bool, error) {
	var c gateCut
	r := g.vertices
	cornerFound := false
	for i, b := range r {
		if abs(g.delta(g.arc[i]-want)) > g.half+g.margin {
			continue
		}
		a, d := r[(i+len(r)-1)%len(r)], r[(i+1)%len(r)]
		if g.sign*cross(a, b, d) > 0 && turn(a, b, d) >= 20 {
			cornerFound = true
			break
		}
	}
	if !cornerFound {
		return c, false, nil
	}
	axis := along(right(dir), sub(g.point(want+.5*g.Cell), g.point(want-.5*g.Cell)))
	var center, left, right xy
	clear := false
	for out := .05 * g.Cell; out <= g.MaxOutset*g.Cell; out += .1 * g.Cell {
		if !(out+.1*g.Cell > out) {
			return c, false, errors.New("gate corner step cannot advance")
		}
		center = add(base, mul(dir, out))
		left, right = g.towerPair(center, axis, xy{g.half, g.half})
		if !inside(r, left) && !inside(r, right) && !inside(r, center) && !g.crosses(left, right) {
			clear = true
			break
		}
	}
	if !clear {
		return c, false, nil
	}
	var a, b gateFoot
	fits := false
	for _, cells := range []float32{1, 1.5} {
		reach := cells * g.Cell
		if 4*reach >= g.perimeter {
			break
		}
		a = g.snap(gateFoot{g.point(want - reach), want - reach}, true)
		b = g.snap(gateFoot{g.point(want + reach), want + reach}, false)
		if !g.crosses(a.point, left) && !g.crosses(right, b.point) && !inside(r, midpoint(a.point, left)) && !inside(r, midpoint(b.point, right)) {
			fits = true
			break
		}
	}
	if !fits {
		return c, false, nil
	}
	left, right = g.towerPair(center, axis, g.widths(a.point, left, right, b.point))
	c = gateCut{start: a.arc, end: b.arc, a: a.point, b: b.point, withA: true, withB: true, house: true, towers: []xy{left, right}, centers: []xy{center}}
	for c.start < 0 {
		c.start += g.perimeter
		c.end += g.perimeter
	}
	for c.start >= g.perimeter {
		c.start -= g.perimeter
		c.end -= g.perimeter
	}
	ok, err := g.checkHouse(c)
	return c, ok, err
}

func (g *gateRing) sideHouse(base, dir, tangent, normal xy, square float32) (gateCut, bool, error) {
	var c gateCut
	axis := along(right(dir), tangent)
	out := g.half*abs(dot(axis, normal))/square + g.Outset*g.Cell/square
	if out > g.MaxOutset*g.Cell {
		return c, false, nil
	}
	back := dir
	if square < .8660254 {
		shift := float32(.5)
		if dot(dir, tangent) < 0 {
			shift = -shift
		}
		back = add(mul(normal, .8660254), mul(tangent, shift))
	}
	back = mul(back, -1)
	center := add(base, mul(dir, out))
	maxRay := 2*out + 2*g.Cell
	width := xy{g.half, g.half}
	var a, b gateFoot
	var left, right xy
	for pass := range 2 {
		left, right = g.towerPair(center, axis, width)
		var ok bool
		if a, ok = g.foot(left, back, maxRay); !ok {
			return c, false, nil
		}
		if b, ok = g.foot(right, back, maxRay); !ok {
			return c, false, nil
		}
		a, b = g.snap(a, true), g.snap(b, false)
		if pass == 0 {
			width = g.widths(a.point, left, right, b.point)
		}
	}
	span := g.wrap(b.arc - a.arc)
	if span <= 0 || span >= .5*g.perimeter {
		return c, false, nil
	}
	c = gateCut{start: a.arc, end: a.arc + span, a: a.point, b: b.point,
		withA: distance(a.point, left) >= .1*g.Cell, withB: distance(right, b.point) >= .1*g.Cell,
		house: true, towers: []xy{left, right}, centers: []xy{center}}
	ok, err := g.checkHouse(c)
	return c, ok, err
}

func (g *gateRing) straddle(want float32, dir xy) (gateCut, bool) {
	if 4*(g.half+g.margin) >= g.perimeter {
		return gateCut{}, false
	}
	r := g.vertices
	anyCorner := false
	for i, p := range r {
		if abs(g.delta(g.arc[i]-want)) > g.half+g.margin {
			continue
		}
		if turn(r[(i+len(r)-1)%len(r)], p, r[(i+1)%len(r)]) > g.MinAngle {
			return gateCut{}, false
		}
		anyCorner = true
	}
	if !anyCorner {
		return gateCut{}, false
	}
	a, b := g.point(want-g.half), g.point(want+g.half)
	chord := distance(a, b)
	if chord <= g.half || dot(dir, div(mul(right(sub(b, a)), g.sign), chord)) < g.cosSkew {
		return gateCut{}, false
	}
	c := gateCut{start: want - g.half, end: want + g.half, towers: []xy{a, b}, centers: []xy{midpoint(a, b)}}
	for c.start < 0 {
		c.start += g.perimeter
		c.end += g.perimeter
	}
	return c, true
}

func (g *gateRing) place(i int, tangent, normal, dir, at xy, want, square float32) (gateCut, bool, error) {
	if c, ok := g.straddle(g.arc[i]+want, dir); ok {
		return c, true, nil
	}
	a := g.vertices[i]
	low, high := g.half+g.margin, g.arc[i+1]-g.arc[i]-g.half-g.margin
	mid := max(low, min(high, want))
	shift := abs(mid - want)
	if high < low || square < g.cosSkew || shift > .5*g.half {
		back := sub(at, div(mul(dir, g.OffsetComp), square))
		pos := dot(sub(back, a), tangent)
		base := add(a, mul(tangent, pos))
		if c, ok, err := g.cornerHouse(g.arc[i]+pos, base, dir); ok || err != nil {
			return c, ok, err
		}
		if c, ok, err := g.sideHouse(base, dir, tangent, normal, square); ok || err != nil {
			return c, ok, err
		}
		if high < low || shift > g.half {
			return gateCut{}, false, nil
		}
	}
	left, right := add(a, mul(tangent, mid-g.half)), add(a, mul(tangent, mid+g.half))
	return gateCut{start: g.arc[i] + mid - g.half, end: g.arc[i] + mid + g.half,
		towers: []xy{left, right}, centers: []xy{add(a, mul(tangent, mid))}}, true, nil
}
