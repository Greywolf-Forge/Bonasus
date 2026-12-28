// SPDX-License-Identifier: MIT
package citylayout

import (
	"cmp"
	"errors"
	"math"
	"slices"
	"strings"

	"bonasusx5/internal/lsystem"
)

func (s *wallSite) roads(roads []lsystem.CityWallRoad, plotSize float32) ([][2]xy, error) {
	var lines [][2]xy
	for _, r := range roads {
		d := sub(r.Point, s.origin)
		if abs(d[0]) > 2*plotSize || abs(d[1]) > 2*plotSize {
			continue
		}
		key := strings.ToLower(strings.ReplaceAll(r.File, "\\", "/"))
		spans, ok := s.Routes[key[:min(len(key), 259)]]
		if !ok {
			if !r.Home {
				lines = append(lines, [2]xy{s.rotate(midpoint(r.Point, s.origin), true), s.rotate(r.Point, true)})
			}
			continue
		}
		if r.Quarter < 0 || r.Quarter > 3 {
			return nil, errors.New("bad route quarter")
		}
		for _, v := range spans {
			var seg [2]xy
			for i := range seg {
				p := xy{v[2*i], v[2*i+1]}
				for range r.Quarter {
					p = right(p)
				}
				seg[i] = s.rotate(add(r.Point, p), true)
			}
			lines = append(lines, seg)
		}
	}
	return lines, nil
}

type roadEnd struct {
	depth float32
	loose bool
}
type roadNetwork struct {
	lines [][2]xy
	ends  [][2]roadEnd
}

func (g *gateRing) depth(p xy) float32 {
	nearest := float32(math.MaxFloat32)
	for i, a := range g.moved {
		nearest = min(nearest, segmentDistance(p, a, g.moved[(i+1)%len(g.moved)]))
	}
	if !inside(g.moved, p) {
		return -nearest
	}
	return nearest
}
func (g *gateRing) network(lines [][2]xy) roadNetwork {
	result := roadNetwork{lines: lines, ends: make([][2]roadEnd, len(lines))}
	for i, line := range lines {
		for j, p := range line {
			e := roadEnd{g.depth(p), true}
			for k, pair := range lines {
				if k != i && (distance(p, pair[0]) <= 3 || distance(p, pair[1]) <= 3) {
					e.loose = false
					break
				}
			}
			result.ends[i][j] = e
		}
	}
	return result
}

type roadCross struct {
	along      float32
	segment    int
	point, dir xy
}

func (r roadNetwork) crossings(a, b, base, tangent, normal xy) []roadCross {
	var list []roadCross
	edge := sub(b, a)
	for i, line := range r.lines {
		d := sub(line[1], line[0])
		den := det(edge, d)
		if abs(den) < 1e-6 {
			continue
		}
		at := sub(line[0], a)
		u, v := det(at, d)/den, det(at, edge)/den
		if u < 0 || u > 1 || v < 0 || v > 1 {
			continue
		}
		n := length(d)
		if n < 1e-4 {
			continue
		}
		p := lerp(a, b, u)
		list = append(list, roadCross{dot(sub(p, base), tangent), i, p, along(div(d, n), normal)})
	}
	slices.SortStableFunc(list, func(a, b roadCross) int { return cmp.Compare(a.along, b.along) })
	return list
}

func (r roadNetwork) joins(crossings []roadCross, depth float32) bool {
	seen := make([]bool, len(r.lines))
	stack := make([]int, 0, len(crossings))
	for _, c := range crossings {
		if !seen[c.segment] {
			seen[c.segment] = true
			stack = append(stack, c.segment)
		}
	}
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for j, e := range r.ends[i] {
			if e.depth >= depth {
				return true
			}
			if e.depth < 0 {
				continue
			}
			for k, pair := range r.ends {
				if seen[k] {
					continue
				}
				for l, f := range pair {
					if f.depth < 0 {
						continue
					}
					d := distance(r.lines[i][j], r.lines[k][l])
					if d <= 3 || e.loose && f.loose && d <= 25 {
						seen[k] = true
						stack = append(stack, k)
						break
					}
				}
			}
		}
	}
	return false
}

func (g *gateRing) leaves(lines [][2]xy, at xy) (bool, error) {
	for _, line := range lines {
		n, err := sampleCount(line[0], line[1], g.margin)
		if err != nil {
			return false, err
		}
		n = max(1, n)
		for k := 0; k <= n; k++ {
			p := lerp(line[0], line[1], float32(k)/float32(n))
			if distance(p, at) <= 1.5*g.Cell && g.depth(p) <= -.6*g.Cell {
				return true, nil
			}
		}
	}
	return false, nil
}

func (s *wallSite) gates(r []xy, lines [][2]xy) ([]xy, []wallGate, error) {
	if len(lines) == 0 || len(r) < 3 {
		return r, nil, nil
	}
	g, err := s.measure(r)
	if err != nil {
		return nil, nil, err
	}
	if g.perimeter == 0 {
		return r, nil, nil
	}
	network := g.network(lines)
	var cuts []gateCut
	for i, a := range r {
		j := (i + 1) % len(r)
		size := g.arc[i+1] - g.arc[i]
		if size <= 0 {
			continue
		}
		tangent := div(sub(r[j], a), size)
		normal := mul(right(tangent), g.sign)
		list := network.crossings(g.moved[i], g.moved[j], a, tangent, normal)
		for len(list) > 0 {
			n := 1
			for n < len(list) && list[n].along-list[n-1].along <= .6*g.Cell {
				n++
			}
			group := list[:n]
			list = list[n:]
			var alongWall float32
			var dir, at xy
			for _, c := range group {
				alongWall += c.along
				dir = add(dir, c.dir)
				at = add(at, c.point)
			}
			alongWall /= float32(n)
			at = div(at, float32(n))
			l := length(dir)
			if l < 1e-4 {
				continue
			}
			dir = div(dir, l)
			square := dot(dir, normal)
			if square < .2 || !network.joins(group, .6*g.Cell) {
				continue
			}
			exits, err := g.leaves(lines, at)
			if err != nil {
				return nil, nil, err
			}
			if !exits {
				continue
			}
			c, ok, err := g.place(i, tangent, normal, dir, at, alongWall, square)
			if err != nil {
				return nil, nil, err
			}
			if ok {
				c.cross = add(a, mul(tangent, alongWall))
				c.square = square
				cuts = append(cuts, c)
			}
		}
	}
	points, gates := g.insert(cuts)
	return points, gates, nil
}
