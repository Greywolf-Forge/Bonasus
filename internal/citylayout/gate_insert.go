// SPDX-License-Identifier: MIT
package citylayout

import (
	"cmp"
	"slices"
)

func gateOrder(a, b gateCut) int { return cmp.Compare(a.start, b.start) }

func (g *gateRing) compatible(cuts []gateCut) []gateCut {
restart:
	for i, c := range cuts {
		for j := i + 1; j < len(cuts); j++ {
			if distance(c.cross, cuts[j].cross) > .6*g.Cell {
				continue
			}
			drop := j
			if cuts[j].square > c.square {
				drop = i
			}
			cuts = slices.Delete(cuts, drop, drop+1)
			goto restart
		}
	}
	slices.SortStableFunc(cuts, gateOrder)
	var kept []gateCut
	for _, c := range cuts {
		if len(kept) == 0 || c.start >= kept[len(kept)-1].end+g.margin {
			kept = append(kept, c)
			continue
		}
		last := &kept[len(kept)-1]
		join := midpoint(last.towers[len(last.towers)-1], c.towers[0])
		merged := *last
		merged.end = max(last.end, c.end)
		merged.b, merged.withB = c.b, c.withB
		merged.house = last.house || c.house
		merged.towers = slices.Concat(last.towers, c.towers)
		merged.centers = slices.Concat(last.centers, c.centers)
		if g.sharpest(merged, merged.path()) >= g.MinCornerAngle && !inside(g.vertices, join) {
			*last = merged
		}
	}
	if n := len(kept); n > 1 && kept[0].start+g.perimeter < kept[n-1].end+g.margin {
		kept = kept[:n-1]
	}
	return kept
}

func cutContains(cuts []gateCut, d float32) bool {
	for _, c := range cuts {
		if d > c.start && d < c.end {
			return true
		}
	}
	return false
}

func (g *gateRing) insert(cuts []gateCut) ([]xy, []wallGate) {
	r := g.vertices
	kept := g.compatible(cuts)
	if len(kept) == 0 {
		return r, nil
	}
	start := -1
	for i := range r {
		at := g.arc[i]
		if !cutContains(kept, at) && !cutContains(kept, at+g.perimeter) && !cutContains(kept, at-g.perimeter) {
			start = i
			break
		}
	}
	if start < 0 {
		return r, nil
	}
	for i := range kept {
		c := &kept[i]
		span := c.end - c.start
		c.start = g.wrap(c.start - g.arc[start])
		c.end = c.start + span
	}
	slices.SortStableFunc(kept, gateOrder)
	relative := func(i int) float32 {
		d := g.arc[i] - g.arc[start]
		if d < 0 {
			d += g.perimeter
		}
		return d
	}
	out := make([]xy, 0, len(r)+len(kept)*2)
	push := func(p xy) {
		if len(out) == 0 || distance(out[len(out)-1], p) > .01 {
			out = append(out, p)
		}
	}
	next := 0
	for j := range r {
		i := (start + j) % len(r)
		a, b := relative(i), g.perimeter
		if j+1 < len(r) {
			b = relative((i + 1) % len(r))
		}
		if !cutContains(kept, a) {
			push(r[i])
		}
		for next < len(kept) && kept[next].start >= a && (kept[next].start < b || j+1 == len(r)) {
			for _, p := range kept[next].path() {
				push(p)
			}
			next++
		}
	}
	if len(out) > 1 && distance(out[0], out[len(out)-1]) <= .01 {
		out = out[:len(out)-1]
	}
	if len(out) < 4 {
		return r, nil
	}
	var gates []wallGate
	for _, c := range kept {
		for _, center := range c.centers {
			gates = append(gates, wallGate{center, !c.house})
		}
	}
	return out, gates
}
