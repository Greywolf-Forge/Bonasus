// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
)

type CityWallLayout struct {
	Root                              lsystem.DefinitionDimensions
	Leaves                            []lsystem.InstanceFootprintInput
	Frame                             lsystem.DefinitionTransform
	Tweak                             [2]float32
	LargeLeafMinSize, LargeLeafMargin int
}

type cityWallGrid struct {
	w, h  int
	cells []byte
}

func (g *cityWallGrid) stamp(leaf lsystem.InstanceFootprintInput, layout *CityWallLayout) error {
	corners, err := lsystem.InstanceFootprintCorners(leaf, lsystem.DefinitionPrecision24)
	if err != nil {
		return err
	}
	extent, err := lsystem.InstanceFootprintDimensions(leaf, lsystem.DefinitionPrecision24)
	if err != nil {
		return err
	}

	coords := [4]float64{pc24.Add(float64(g.w/6), float64(corners[0][0])), pc24.Add(float64(g.h/6), float64(corners[0][1])), float64(extent.Width), float64(extent.Height)}
	var r [4]int
	for i, v := range coords {
		if math.IsNaN(v) || math.Abs(v) > math.MaxInt32 || int(v)*3 < math.MinInt32 || int(v)*3 > math.MaxInt32 {
			return errors.New("city wall stamp outside signed grid coordinates")
		}
		r[i] = 3 * int(v)
	}
	x, y, w, h := r[0], r[1], r[2], r[3]

	if m := layout.LargeLeafMargin; m > 0 && w >= 3*layout.LargeLeafMinSize && h >= 3*layout.LargeLeafMinSize {
		x -= m
		y -= m
		w += 2 * m
		h += 2 * m
	}
	if w <= 0 || h <= 0 {
		return nil
	}
	if x < math.MinInt32 || y < math.MinInt32 || x+w > math.MaxInt32 || y+h > math.MaxInt32 {
		return errors.New("city wall stamp overflow")
	}
	clamp := func(i, n int) int { return max(0, min(i, n-1)) }

	a, b := clamp(x, g.w), clamp(x+w-1, g.w)
	for row, last := clamp(y, g.h), clamp(y+h-1, g.h); row <= last; row++ {
		for column := a; column <= b; column++ {
			g.cells[row*g.w+column] = 1
		}
	}
	return nil
}

func (g *cityWallGrid) largest() {
	var best, q []int
	for first, occupied := range g.cells {
		if occupied == 0 {
			continue
		}
		g.cells[first] = 0
		q = append(q[:0], first)
		for head := 0; head < len(q); head++ {
			k := q[head]
			add := func(n int) {
				if g.cells[n] != 0 {
					g.cells[n] = 0
					q = append(q, n)
				}
			}

			if k%g.w != g.w-1 {
				add(k + 1)
			}
			if k%g.w != 0 {
				add(k - 1)
			}
			if k+g.w < len(g.cells) {
				add(k + g.w)
			}
		}
		if len(q) > len(best) {
			best = append(best[:0], q...)
		}
	}
	for _, k := range best {
		g.cells[k] = 1
	}
}

func (g *cityWallGrid) boundary() int {
	for y := 1; y < g.h-1; y++ {
	next:
		for x := 1; x < g.w-1; x++ {
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if g.cells[(y+dy)*g.w+x+dx] == 0 {
						continue next
					}
				}
			}
			g.cells[y*g.w+x] = 3
		}
	}
	first := -1
	for k, cell := range g.cells {
		if cell != 1 {
			continue
		}
		x, y := k%g.w, k/g.w
		g.cells[k] = 0
		for row := max(0, y-1); row <= min(g.h-1, y+1); row++ {
			for col := max(0, x-1); col <= min(g.w-1, x+1); col++ {
				if g.cells[row*g.w+col] == 3 {
					g.cells[k] = 1
					if first < 0 {
						first = k
					}
				}
			}
		}
	}
	return first
}

func TraceCityWall(layout CityWallLayout) ([][2]float32, error) {
	if err := lsystem.ValidateInstanceTransform(layout.Frame); err != nil {
		return nil, err
	}
	for _, size := range []float32{layout.Root.Width, layout.Root.Height} {
		if !builderFinite(size) || size < 1 || math.Trunc(float64(size))*3 > math.MaxUint16 {
			return nil, fmt.Errorf("city wall grid dimension %g exceeds native range", size)
		}
	}
	w, h := 3*int(layout.Root.Width), 3*int(layout.Root.Height)
	g := cityWallGrid{w: w, h: h, cells: make([]byte, w*h)}
	for _, leaf := range layout.Leaves {
		if err := g.stamp(leaf, &layout); err != nil {
			return nil, err
		}
	}
	g.largest()
	k := g.boundary()
	if k < 0 {
		return nil, errors.New("city wall has no occupied boundary")
	}
	dirs := [4][2]int{{1, 0}, {0, 1}, {-1, 0}, {0, -1}}
	var ring [][2]float32
	prev := -1
walk:
	for {
		x, y := k%w, k/w
		g.cells[k] = 2
		for i := range 4 {
			dir := (max(prev, 0) + i) % 4
			nx, ny := x+dirs[dir][0], y+dirs[dir][1]
			if nx < 0 || nx >= w || ny < 0 || ny >= h || g.cells[ny*w+nx] != 1 {
				continue
			}
			if dir != prev {
				const third = float64(float32(1.0 / 3.0))
				axis := func(index, center int, tweak float32) float32 {
					return float32(pc24.Sub(pc24.Mul(pc24.Add(float64(index), float64(tweak)), third), float64(center)))
				}
				local := [3]float32{axis(x, w/6, layout.Tweak[0]), axis(y, h/6, layout.Tweak[1]), 0}
				at := lsystem.InstancePoint(layout.Frame, local, lsystem.DefinitionPrecision24)
				if !builderFinitePoint(at) {
					return nil, errors.New("nonfinite wall outline point")
				}
				ring = append(ring, [2]float32{at[0], at[1]})
				prev = dir
			}
			k = ny*w + nx
			continue walk
		}
		break
	}
	if len(ring) == 0 {
		return nil, errors.New("city wall perimeter has no edge")
	}
	return append(ring, ring[0]), nil
}

func OffsetBuilderPath(points [][2]float32, amount float32, forward bool) ([][2]float32, error) {
	if len(points) == 0 {
		return nil, nil
	}
	if len(points) == 1 || !builderFinite(amount) {
		return nil, errors.New("invalid builder offset or singleton path")
	}
	p := builderPath{points: make([][3]float32, len(points))}
	for i := range points {
		j := i
		if !forward {
			j = len(points) - 1 - i
		}
		p.points[i] = [3]float32{points[j][0], points[j][1], 0}
		if !builderFinitePoint(p.points[i]) {
			return nil, errors.New("nonfinite builder offset input")
		}
	}
	p.closed = wallSeam(p.points, 2)
	out := make([][2]float32, len(points))
	for i, q := range p.points {
		v := p.offset(i, amount)
		for j := range v {
			out[i][j] = float32(pc24.Add(float64(v[j]), float64(q[j])))
			if !builderFinite(out[i][j]) {
				return nil, fmt.Errorf("undefined builder path offset at %d", i)
			}
		}
	}
	if p.closed {
		out[len(out)-1] = out[0]
	}
	return out, nil
}

func ProjectCityWall(offset [][2]float32, center [2]float32, height func([2]float32) (float32, error)) (WallPath, error) {
	if height == nil || !builderFinite(center[0]) || !builderFinite(center[1]) {
		return WallPath{}, errors.New("missing wall relief or plot point")
	}
	ref, err := height(center)
	if err != nil {
		return WallPath{}, err
	}
	if !builderFinite(ref) {
		return WallPath{}, errors.New("nonfinite wall reference level")
	}
	points := make([][3]float32, len(offset))
	for i, p := range offset {
		z, err := height(p)
		if err != nil {
			return WallPath{}, err
		}
		points[i] = [3]float32{p[0] - center[0], p[1] - center[1], (z + float32(0)) - ref}
		if !builderFinitePoint(points[i]) {
			return WallPath{}, errors.New("nonfinite projected wall point")
		}
	}
	return WallPath{Points: points, Closed: BuilderClosedXYZ(points)}, nil
}
