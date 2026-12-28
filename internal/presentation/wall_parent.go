// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

type builderPath struct {
	points [][3]float32
	closed bool
}

func BuilderClosedXYZ(points [][3]float32) bool { return len(points) > 1 && wallSeam(points, 3) }

func wallSeam(points [][3]float32, axes int) bool {
	a, b := points[0], points[len(points)-1]
	term := func(i int) float64 {
		d := pc24.Sub(float64(a[i]), float64(b[i]))
		if axes == 2 {
			d = float64(float32(d))
		}
		return pc24.Mul(d, d)
	}
	square := term(0)
	if axes == 3 {
		square = pc24.Add(term(2), square)
	}
	return pc24.Add(square, term(1)) < float64(math.Float32frombits(0x3c23d70a))
}
func builderUnit(v [2]float32) [2]float32 {
	x, y := float64(v[0]), float64(v[1])
	length := pc24.Sqrt(pc24.Add(pc24.Mul(x, x), pc24.Mul(y, y)))
	if length <= float64(math.Float32frombits(0x358637bd)) {
		return [2]float32{}
	}
	scale := pc24.Div(1, length)
	return [2]float32{float32(pc24.Mul(scale, x)), float32(pc24.Mul(scale, y))}
}
func (p builderPath) tangent(i int) [2]float32 {
	if i == len(p.points)-1 {
		i--
	}
	a, b := p.points[i], p.points[i+1]
	return builderUnit([2]float32{float32(pc24.Sub(float64(b[0]), float64(a[0]))), float32(pc24.Sub(float64(b[1]), float64(a[1])))})
}
func (p builderPath) normal(i int) [2]float32 { t := p.tangent(i); return [2]float32{-t[1], t[0]} }
func (p builderPath) bisector(i int) [2]float32 {
	last := len(p.points) - 1
	if !p.closed && (i == 0 || i == last) {
		return p.normal(i)
	}
	prev, next := i-1, i
	if i == 0 || i == last {
		prev, next = 0, last
	}
	a, b := p.normal(prev), p.normal(next)
	return builderUnit([2]float32{float32(pc24.Add(float64(a[0]), float64(b[0]))), float32(pc24.Add(float64(a[1]), float64(b[1])))})
}
func (p builderPath) miter(i int) [2]float32 { return p.offset(i, 1) }
func (p builderPath) offset(i int, amount float32) [2]float32 {
	last := len(p.points) - 1
	if p.closed && i == last {
		i = 0
	}
	d := p.bisector(i)
	if !p.closed && (i == 0 || i == last) {
		return [2]float32{float32(pc24.Mul(float64(d[0]), float64(amount))), float32(pc24.Mul(float64(d[1]), float64(amount)))}
	}
	prev := i - 1
	if i == 0 {
		prev = last
	}
	a, b := p.tangent(prev), p.tangent(i)
	dot := pc24.Add(pc24.Mul(-float64(a[0]), float64(b[0])), pc24.Mul(-float64(a[1]), float64(b[1])))
	x := float64(float32(min(max(dot, -1), 1)))
	root := pc24.Sqrt(pc24.Mul(pc24.Add(1, x), pc24.Sub(1, x)))
	d[0], d[1] = pc24.Miter(root, x, d[0], d[1], amount)
	return d
}

func builderColumns(x, y [2]float32, up [3]float32) [9]float32 {
	return [9]float32{x[0], y[0], up[0], x[1], y[1], up[1], 0, 0, up[2]}
}
func builderFrameDirection(d, t, n [2]float32) [2]float32 {
	d = builderUnit(d)
	dot := func(v [2]float32) float32 {
		return float32(pc24.Add(pc24.Mul(float64(d[1]), float64(v[1])), pc24.Mul(float64(d[0]), float64(v[0]))))
	}
	return [2]float32{dot(t), dot(n)}
}
func builderPieceAt(a, b [3]float32, index, used, total int, length float32) builderPiece {
	l, r := pc24.Div(float64(index), float64(total)), pc24.Div(float64(index+used), float64(total))
	m := float32(pc24.Mul(pc24.Add(r, l), .5))
	var center [3]float32
	for k := range 2 {
		first := float32(pc24.Mul(pc24.Sub(1, float64(m)), float64(a[k])))
		second := float32(pc24.Mul(float64(m), float64(b[k])))
		center[k] = float32(pc24.Add(float64(first), float64(second)))
	}
	leftZ := pc24.Add(pc24.Mul(pc24.Sub(1, l), float64(a[2])), pc24.Mul(l, float64(b[2])))
	rightZ := pc24.Add(pc24.Mul(pc24.Sub(1, r), float64(a[2])), float64(float32(pc24.Mul(r, float64(b[2])))))
	return builderPiece{float32(pc24.Mul(pc24.Div(float64(used), float64(total)), float64(length))), float32(leftZ), float32(rightZ), center}
}

func BuildWallParent(points [][3]float32, plotSize float32, segment, post WallTemplate, src WallBuilderSources) ([]WallPart, error) {
	if len(points) < 2 || !builderFinite(plotSize) || plotSize <= 0 || src.Normalize == nil {
		return nil, errors.New("Great Wall builder requires path, plot size and live source owners")
	}
	plan := BuilderPlan{Points: points, Segments: []BuilderSegment{{Enabled: true, Units: 1}}, Edges: make([]BuilderEdge, len(points)-1),
		Posts: make([]BuilderPost, len(points)), PostTemplates: 1, PostOrientation: 1,
		UnitLength: plotSize, MainScale: math.Float32frombits(0x3eb33333), HeightScale: 1.5, Shear: true,
		Acquire: func(isPost bool, _ int) (WallTemplate, error) {
			if isPost {
				return post, nil
			}
			return segment, nil
		},
	}
	for i := range plan.Edges {
		plan.Edges[i] = BuilderEdge{Enabled: true, Selected: -1, Alignment: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}}
	}
	postCount := len(points)
	closed3 := BuilderClosedXYZ(points)
	if closed3 {
		postCount--
	}
	for i := 0; i < postCount; i++ {
		plan.Posts[i].Enabled = i%11 == 0 && i/11 < postCount/11 || !closed3 && i == postCount-1
	}
	parts, err := plan.Generate(src)
	if err != nil {
		return nil, err
	}
	result := make([]WallPart, 0, len(parts))
	for _, post := range []bool{false, true} {
		for _, p := range parts {
			if p.Post != post {
				continue
			}
			center, err := src.Normalize(p.Center)
			if err != nil {
				return nil, err
			}
			if !builderFinitePoint(center) {
				return nil, errors.New("nonfinite Great Wall placement")
			}
			part, err := p.Place(center)
			if err != nil {
				return nil, err
			}
			result = append(result, part)
		}
	}
	return result, nil
}
