// SPDX-License-Identifier: MIT
package presentation

import (
	"iter"
	"math"
)

const strategyHalfWidth = 20

type StrategyVertex struct {
	X, Y, U, V float32
}

type StrategySpan [4]StrategyVertex

func (s StrategySpan) Contains(x, y float32) bool {
	side := func(a, b StrategyVertex) float32 {
		return (b.X-a.X)*(y-a.Y) - (b.Y-a.Y)*(x-a.X)
	}
	inside := func(a, b, c StrategyVertex) bool {
		u, v, w := side(a, b), side(b, c), side(c, a)
		return u+v+w != 0 && (u >= 0 && v >= 0 && w >= 0 || u <= 0 && v <= 0 && w <= 0)
	}
	return inside(s[0], s[1], s[2]) || inside(s[2], s[1], s[3])
}

func (view MapProjection) strategyVertex(x, y, z float64, u, v float32) (StrategyVertex, bool) {
	if f := view.Perspective; f != nil {
		if view.Globe != nil {
			q, ok := view.Globe.MapPoint(float32(x), float32(y))
			if !ok {
				return StrategyVertex{}, false
			}
			x, y, z = float64(q[0]), float64(q[1]), float64(q[2])
		}
		sx, sy, depth := f.Project([3]float64{x, y, z})
		return StrategyVertex{float32(sx), float32(sy), u, v}, depth >= f.Near && depth <= f.Far
	}
	size := view.Landscape.PlotSize()
	sx, sy := view.ScreenFromMap(float32(view.Width)*.5+float32(x)/size, float32(view.Height)*.5-float32(y)/size)
	return StrategyVertex{sx, sy, u, v}, true
}

func (l StrategyLine) Ribbon(view MapProjection) iter.Seq[StrategySpan] {
	return func(yield func(StrategySpan) bool) {
		points := l.Points
		distance := func(a, b [3]float32) float64 {
			return math.Hypot(float64(b[0])-float64(a[0]), float64(b[1])-float64(a[1]))
		}
		total := 0.0
		for i := 1; i < len(points); i++ {
			total += distance(points[i-1], points[i])
		}
		if total == 0 {
			return
		}
		var left, right StrategyVertex
		var valid bool
		var length float64
		for i, p := range points {
			before, after := points[max(i-1, 0)], points[min(i+1, len(points)-1)]
			length += distance(before, p)
			d := distance(before, after)
			if d == 0 {

				after = p
				d = distance(before, after)
				if d == 0 {
					continue
				}
			}
			dx := (float64(after[1]) - float64(before[1])) * strategyHalfWidth / d
			dy := (float64(before[0]) - float64(after[0])) * strategyHalfWidth / d
			x, y, z, v := float64(p[0]), float64(p[1]), float64(p[2]), float32(length/total)
			a, okA := view.strategyVertex(x-dx, y-dy, z, 0, v)
			b, okB := view.strategyVertex(x+dx, y+dy, z, 1, v)
			if valid && okA && okB && !yield(StrategySpan{left, right, a, b}) {
				return
			}
			left, right, valid = a, b, okA && okB
		}
	}
}
