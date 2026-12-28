package minimap

import (
	"errors"
	"image"
	"math"
)

type Edges struct{ Left, Top, Right, Bottom float32 }
type Section struct{ Requested, Fitted Edges }

func (s Section) FittedEdges() Edges {
	if s.Fitted == (Edges{}) {
		return Edges{0, 0, 1, 1}
	}
	return s.Fitted
}

func disclosed(size image.Point, wx, wy bool, revealed []byte) Edges {
	cols, rows := make([]bool, size.X), make([]bool, size.Y)
	for y := range size.Y {
		for x := range size.X {
			if revealed[y*size.X+x] != 0 {
				cols[x] = true
				rows[y] = true
			}
		}
	}
	axis := func(seen []bool, wrap bool) (int, int) {
		first, last := -1, -1
		seam := wrap && seen[0]
		gap := false
		for i, yes := range seen {
			if !yes {
				gap = true
				continue
			}
			if first == -1 && (!seam || gap) {
				first = i
			}
			if !seam || !gap {
				last = i
			}
		}
		if last <= first {
			last += len(seen)
		}
		return first, last
	}
	x0, x1 := axis(cols, wx)
	y0, y1 := axis(rows, wy)
	w, h := float32(size.X), float32(size.Y)
	dx, dy := 1/w, 1/h
	area := Edges{float32(x0)/w - 6*dx, 1 - float32(y1)/h - 4*dy - dy, float32(x1)/w + 6*dx + dx, 1 - float32(y0)/h + 4*dy}
	fix := func(lo, hi *float32, wrap bool) {
		if !wrap {
			*lo = max(0, *lo)
			*hi = min(1, *hi)
		}
		if *hi-*lo > 1 {
			*lo = 0
			*hi = 1
		}
		for *lo < 0 {
			*hi++
			*lo++
		}
	}
	fix(&area.Left, &area.Right, wx)
	fix(&area.Top, &area.Bottom, wy)
	return area
}

func ComputeSection(grid image.Point, wrapX, wrapY bool, plot [2]float32, bounds [4]float32, override Edges, whole, outside bool, revealed []byte) (Section, error) {
	req := override
	if req.Left == req.Right {
		if whole {
			req = Edges{0, 0, 1, 1}
			outside = true
		} else {
			if grid.X <= 0 || grid.Y <= 0 || grid.X > math.MaxInt/grid.Y || len(revealed) != grid.X*grid.Y {
				return Section{}, errors.New("minimap section needs its actual current disclosure plane")
			}
			req = disclosed(grid, wrapX, wrapY, revealed)
		}
	} else {
		outside = true
	}
	width, height := float32(math.Abs(float64(req.Right-req.Left))), float32(math.Abs(float64(req.Bottom-req.Top)))
	sw, sh := bounds[1]-bounds[0], bounds[3]-bounds[2]
	if !(grid.X > 0 && grid.Y > 0 && plot[0] > 0 && plot[1] > 0 && width > 0 && height > 0 && sw > 0 && sh > 0) {
		return Section{}, errors.New("invalid source minimap extent")
	}
	worldW, worldH := float32(grid.X)*plot[0], float32(grid.Y)*plot[1]
	aspect := float32(width*worldW) / float32(height*worldH)
	fw := float32(width/aspect) * float32(sw/sh)
	fh := height
	if fw < width {
		fh = float32(width/fw) * height
		fw = width
	}
	cx, cy := (req.Left+req.Right)*.5, (req.Top+req.Bottom)*.5
	fit := Edges{cx - fw*.5, cy - fh*.5, cx + fw*.5, cy + fh*.5}
	if !outside {
		if !wrapX {
			fit.Left = max(0, fit.Left)
			fit.Right = min(1, fit.Right)
		}
		if !wrapY {
			fit.Top = max(0, fit.Top)
			fit.Bottom = min(1, fit.Bottom)
		}
	}
	for _, v := range []float32{fit.Left, fit.Top, fit.Right, fit.Bottom} {
		if math.IsInf(float64(v), 0) || math.IsNaN(float64(v)) {
			return Section{}, errors.New("unrepresentable minimap crop")
		}
	}
	return Section{req, fit}, nil
}
