// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

type WallPath struct {
	Points [][3]float32
	Closed bool
}

type WallPathSources struct {
	PlotCorner     func(x, y int) ([3]float32, error)
	Unwrap         func(point, previous [3]float32) ([3]float32, error)
	DirtyQuadrants func(x, y int) error
	ResampleZ      func(point [3]float32) (float32, error)
}

func (p *WallPath) appendPoint(point [3]float32, src WallPathSources) error {
	if n := len(p.Points); n != 0 {
		var err error
		point, err = src.Unwrap(point, p.Points[n-1])
		if err != nil {
			return err
		}
	}
	p.Points = append(p.Points, point)
	return nil
}

func MakeGreatWallPath(border []WallVertex, src WallPathSources) ([]WallPath, error) {
	if len(border) == 0 || src.PlotCorner == nil || src.Unwrap == nil || src.DirtyQuadrants == nil || src.ResampleZ == nil {
		return nil, errors.New("Great Wall contour requires border, terrain and dirty owners")
	}
	var lines []WallPath
	continuing := false
	for _, v := range border {
		if !v.Emits {
			continuing = false
			continue
		}
		if !continuing {
			lines = append(lines, WallPath{})
		}
		continuing = true
		p, err := src.PlotCorner(v.X, v.Y)
		if err != nil {
			return nil, err
		}
		if err := lines[len(lines)-1].appendPoint(p, src); err != nil {
			return nil, err
		}
		if err := src.DirtyQuadrants(v.X, v.Y); err != nil {
			return nil, err
		}
	}
	if continuing {
		seed, err := src.PlotCorner(border[0].X, border[0].Y)
		if err != nil {
			return nil, err
		}
		if seed == lines[0].Points[0] {
			if len(lines) == 1 {
				lines[0].Closed = true
			} else {
				last := &lines[len(lines)-1]
				for _, p := range lines[0].Points {
					if err := last.appendPoint(p, src); err != nil {
						return nil, err
					}
				}
				lines = lines[1:]
			}
		}
	}
	out := lines[:0]
	for _, line := range lines {
		if len(line.Points) < 2 {
			continue
		}
		points, err := subdivideWall(line)
		if err != nil {
			return nil, err
		}
		work := make([][3]float32, len(points))
		smoothWall(work, points, line.Closed, 15)
		for i, p := range work {
			z, err := src.ResampleZ(p)
			if err != nil {
				return nil, err
			}
			work[i][2] = z
		}
		smoothWall(points, work, line.Closed, 5)
		out = append(out, WallPath{Points: points, Closed: line.Closed})
	}
	return out, nil
}

func subdivideWall(line WallPath) ([][3]float32, error) {
	edges, end := len(line.Points), 0
	if !line.Closed {
		edges--
		end = 1
	}
	const steps = 15
	if edges > (math.MaxInt/12-end)/steps {
		return nil, errors.New("Great Wall subdivision exceeds addressable point storage")
	}
	out := make([][3]float32, edges*steps+end)
	for i := 0; i < edges; i++ {
		a, b := line.Points[i], line.Points[(i+1)%len(line.Points)]
		for j := range steps {
			t := pc24.Round(float64(j) / steps)
			u := pc24.Round(1 - t)
			for axis := range a {
				tb := pc24.Round(t * float64(b[axis]))
				ua := float32(pc24.Round(u * float64(a[axis])))
				if axis != 0 {
					tb = float64(float32(tb))
				}
				out[i*steps+j][axis] = float32(pc24.Round(float64(ua) + tb))
			}
		}
	}
	if end != 0 {
		out[len(out)-1] = line.Points[len(line.Points)-1]
	}
	return out, nil
}

func smoothWall(dst, src [][3]float32, closed bool, window int) {
	n := len(src)
	reciprocal := pc24.Round(1 / float64(window))
	for i := range src {
		var sum [3]float64
		for d := -window / 2; d <= window/2; d++ {
			j := i + d
			if closed {
				j = (j + n) % n
			} else {
				j = min(max(j, 0), n-1)
			}
			for axis, v := range src[j] {
				sum[axis] = pc24.Round(sum[axis] + float64(v))
			}
		}
		for axis, v := range sum {
			dst[i][axis] = float32(pc24.Round(v * reciprocal))
		}
	}
}

func OffsetGreatWallPath(line WallPath) ([][3]float32, error) {
	if len(line.Points) < 2 {
		return nil, errors.New("Great Wall offset requires two points")
	}
	n := len(line.Points)
	if line.Closed {
		n++
	}
	point := func(i int) [3]float32 { return line.Points[i%len(line.Points)] }
	norm := func(v [3]float32) [3]float32 {
		var squared float64
		for _, p := range v {
			squared = pc24.Round(squared + pc24.Round(float64(p)*float64(p)))
		}
		length := pc24.Round(math.Sqrt(squared))
		if length <= float64(math.Float32frombits(0x358637bd)) {
			return [3]float32{}
		}
		scale := pc24.Round(1 / length)
		for a, p := range v {
			v[a] = float32(pc24.Round(float64(p) * scale))
		}
		return v
	}
	side := func(i int) [3]float32 {
		if i == n-1 {
			i--
		}
		a, b := point(i), point(i+1)
		return norm([3]float32{float32(pc24.Round(float64(b[1]) - float64(a[1]))), float32(pc24.Round(float64(a[0]) - float64(b[0]))), 0})
	}
	var distance float64
	first, last := point(0), point(n-1)
	for axis := range first {
		d := pc24.Round(float64(first[axis]) - float64(last[axis]))
		distance = pc24.Round(distance + pc24.Round(d*d))
	}
	seam := distance < float64(math.Float32frombits(0x3c23d70a))
	result := make([][3]float32, n)
	for i := range result {
		direction := side(i)
		if seam || (i > 0 && i < n-1) {
			prev := i - 1
			switch i {
			case 0:
				prev = n - 1
			case n - 1:
				prev = 0
			}
			before := side(prev)
			for a := range direction {
				direction[a] = float32(pc24.Round(float64(direction[a]) + float64(before[a])))
			}
			direction = norm(direction)
		}
		for a, v := range point(i) {
			result[i][a] = float32(pc24.Round(float64(v) + pc24.Round(15*float64(direction[a]))))
		}
	}
	return result, nil
}
