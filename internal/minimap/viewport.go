package minimap

import (
	"errors"
	"math"
)

type Projection struct {
	Contour    [4]float32
	Wrap       [2]bool
	YawDegrees float64
}

type Viewport struct {
	corners [4][2]float32
	wrap    [2]bool
	yaw     float32
}

func (s *Surface) SetViewport(points [4][3]float32, projection Projection) error {
	contour := projection.Contour
	w, h := contour[1]-contour[0], contour[2]-contour[3]
	if !finite(w) || !finite(h) || w <= 0 || h <= 0 {
		return errors.New("invalid minimap landscape extent")
	}
	v := Viewport{wrap: projection.Wrap, yaw: float32(projection.YawDegrees * (math.Pi / 180))}
	if !finite(v.yaw) {
		return errors.New("non-finite minimap yaw")
	}
	for i, p := range points {
		u, t := (p[0]-contour[0])/w, (contour[2]-p[1])/h
		if !finite(u) || !finite(t) {
			return errors.New("non-finite minimap camera footprint")
		}
		v.corners[i] = [2]float32{u, t}
	}
	if s.viewport == nil || *s.viewport != v {
		s.viewport = &v
	}
	return nil
}

func (s *Surface) Viewport() *Viewport { return s.publishedViewport.Load() }

type Outline struct {
	Box     [4][2]float32
	Arrow   [3][2]float32
	Heading bool
}

func (v *Viewport) outline(p [4][2]float32) Outline {
	sn, cs := math.Sincos(float64(v.yaw))
	s, c := float32(sn), float32(cs)
	for k, point := range p {
		p[k] = [2]float32{c*point[0] - s*point[1], s*point[0] + c*point[1]}
	}
	left, right := (p[0][0]+p[1][0])*.5, (p[2][0]+p[3][0])*.5
	top, bottom := (p[0][1]+p[2][1])*.5, (p[1][1]+p[3][1])*.5
	pixel := func(x, y float32) [2]float32 {
		return [2]float32{c*x + s*y, c*y - s*x}
	}
	o := Outline{Box: [4][2]float32{pixel(left, top), pixel(left, bottom), pixel(right, bottom), pixel(right, top)}}
	if math.RoundToEven(float64(v.yaw*(180/math.Pi))) != 0 {
		o.Heading = true
		const base, tip = float32(.6), float32(1.1)
		o.Arrow = [3][2]float32{
			pixel(left*base+right*.4, top),
			pixel((left+right)*.5, tip*top-(tip-1)*bottom),
			pixel(left*(1-base)+right*base, top),
		}
	}
	return o
}

func (v *Viewport) Outlines(section Section, width, height float32, dst []Outline) []Outline {
	dst = dst[:0]
	if v == nil {
		return dst
	}
	e := section.FittedEdges()
	rx, ry := 0, 0
	if v.wrap[0] {
		rx = 1
	}
	if v.wrap[1] {
		ry = 1
	}
	for j := -ry; j <= ry; j++ {
		for i := -rx; i <= rx; i++ {
			var p [4][2]float32
			minX, maxX, minY, maxY := float32(math.MaxFloat32), float32(-math.MaxFloat32), float32(math.MaxFloat32), float32(-math.MaxFloat32)
			for k, src := range v.corners {
				x := (src[0] + float32(i) - e.Left) / (e.Right - e.Left) * width
				y := (src[1] + float32(j) - e.Top) / (e.Bottom - e.Top) * height
				p[k] = [2]float32{x, y}
			}
			line := v.outline(p)
			for _, point := range line.Box {
				minX, maxX = min(minX, point[0]), max(maxX, point[0])
				minY, maxY = min(minY, point[1]), max(maxY, point[1])
			}
			if line.Heading {
				tip := line.Arrow[1]
				minX, maxX = min(minX, tip[0]), max(maxX, tip[0])
				minY, maxY = min(minY, tip[1]), max(maxY, tip[1])
			}
			if maxX >= 0 && minX < width && maxY >= 0 && minY < height {
				dst = append(dst, line)
			}
		}
	}
	return dst
}
