package minimap

import (
	"errors"
	"image"
	"image/color"
	"math"
)

type Composite struct {
	Base    *Base
	Frame   *Frame
	Section Section
	Size    image.Point
	Mode    int
	Linear  bool
}

func rounded(edge float32, span int) float64 {
	v := float64(edge * float32(span))
	whole, frac := math.Modf(v)
	if math.Abs(frac) > .5 {
		whole += math.Copysign(1, frac)
	}
	return whole
}

type samplePoint struct {
	lo, hi int
	mix    float64
}

func coordinate(v float64, n int, linear, wrap bool) samplePoint {
	if linear {
		v -= .5
	}
	i, part := math.Modf(v)
	if part < 0 {
		i--
		part++
	}
	fold := func(k int) int {
		if wrap {
			k %= n
			if k < 0 {
				k += n
			}
			return k
		}
		return max(0, min(n-1, k))
	}
	x := fold(int(i))
	if !linear {
		return samplePoint{x, x, 0}
	}
	return samplePoint{x, fold(int(i) + 1), part}
}

type planeLayout struct {
	size, source, texture image.Point
	edges                 Edges
	linear, wrap          bool
}
type projection struct {
	layout planeLayout
	xs, ys []samplePoint
}

type Sampler struct {
	base, nearest, linear projection
	last                  flashedPicture
}

type flashedPicture struct {
	out    *image.NRGBA
	sample Composite
	cells  []int32
}

func (p *flashedPicture) holds(v Composite, out *image.NRGBA) bool {
	if out == nil || p.out != out || p.sample.Frame == nil {
		return false
	}
	same := p.sample
	same.Frame = v.Frame
	return same == v && p.sample.Frame.samePixels(v.Frame)
}

func sampleAxis(previous []samplePoint, n, units, extent int, lo, hi float32, linear, wrap bool) []samplePoint {
	if cap(previous) < n {
		previous = make([]samplePoint, n)
	} else {
		previous = previous[:n]
	}
	a, b := rounded(lo, units), rounded(hi, units)
	for k := range previous {
		previous[k] = coordinate(a+(b-a)*float64(k)/float64(n), extent, linear, wrap)
	}
	return previous
}
func (p *projection) prepare(layout planeLayout) *projection {
	if p.layout != layout {
		p.xs = sampleAxis(p.xs, layout.size.X, layout.source.X, layout.texture.X, layout.edges.Left, layout.edges.Right, layout.linear, layout.wrap)
		p.ys = sampleAxis(p.ys, layout.size.Y, layout.source.Y, layout.texture.Y, layout.edges.Top, layout.edges.Bottom, layout.linear, layout.wrap)
		p.layout = layout
	}
	return p
}

type mappedPlane struct {
	*projection
	factor float64
	base   *Base
	layer  [][]Pixel
}

func (p mappedPlane) pixel(x, y int) color.NRGBA {
	if p.base != nil {
		return p.base.NRGBAAt(x, y)
	}
	c := p.layer[y][x]
	return color.NRGBA{R: c.R, G: c.G, B: c.B, A: c.A}
}
func (p mappedPlane) at(x, y int) (c [4]float64) {
	a, b := p.xs[x], p.ys[y]
	if a.mix == 0 && b.mix == 0 {
		v := p.pixel(a.lo, b.lo)
		return [4]float64{float64(v.R), float64(v.G), float64(v.B), float64(v.A)}
	}
	for i, y := range [2]int{b.lo, b.hi} {
		wy := [2]float64{1 - b.mix, b.mix}[i]
		for j, x := range [2]int{a.lo, a.hi} {
			weight := wy * [2]float64{1 - a.mix, a.mix}[j]
			v := p.pixel(x, y)
			c[0] += weight * float64(v.R)
			c[1] += weight * float64(v.G)
			c[2] += weight * float64(v.B)
			c[3] += weight * float64(v.A)
		}
	}
	return
}

func (p *mappedPlane) fogAlpha(x, y int) float64 {
	a, b := p.xs[x], p.ys[y]
	top := p.layer[b.lo]
	v00 := top[a.lo].A
	if a.mix == 0 && b.mix == 0 {
		return float64(v00)
	}
	bottom := p.layer[b.hi]
	v01, v10, v11 := top[a.hi].A, bottom[a.lo].A, bottom[a.hi].A
	if v00 == v01 && v00 == v10 && v00 == v11 && (v00 == 0 || v00 == 255) {
		return float64(v00)
	}
	return (1-b.mix)*(1-a.mix)*float64(v00) + (1-b.mix)*a.mix*float64(v01) + b.mix*(1-a.mix)*float64(v10) + b.mix*a.mix*float64(v11)
}

func compositePixel(base *mappedPlane, layers []mappedPlane, fog int, x, y int) color.NRGBA {
	var c [4]float64
	var fogAlpha float64
	start := 0
	if fog >= 0 {
		fogAlpha = layers[fog].fogAlpha(x, y)
		if fogAlpha == 255 {
			start = fog + 1
		}
	}
	if start == 0 {
		c = base.at(x, y)
	}
	for i := start; i < len(layers); i++ {
		if i == fog {
			factor := 1 - fogAlpha/255
			if factor != 1 || i == 0 {
				for k := range 3 {
					c[k] = math.Round(c[k] * factor)
				}
			}
			continue
		}
		p := &layers[i]
		src := p.at(x, y)
		a := src[3] * p.factor / 255
		if a == 0 && i > 0 {
			continue
		}
		for k := range 3 {
			c[k] = math.Round(src[k]*p.factor*a + c[k]*(1-a))
		}
	}
	return color.NRGBA{uint8(math.Round(c[0])), uint8(math.Round(c[1])), uint8(math.Round(c[2])), 255}
}

func (v Composite) Image() (*image.NRGBA, error) {
	return v.ImageInto(nil)
}

func (v Composite) ImageInto(out *image.NRGBA) (*image.NRGBA, error) {
	var sampler Sampler
	return sampler.ImageInto(v, out)
}

func (sampler *Sampler) ImageInto(v Composite, out *image.NRGBA) (*image.NRGBA, error) {
	if v.Base == nil || v.Frame == nil || v.Frame.render != v.Base.Bounds().Size() {
		return nil, errors.New("minimap composite lacks a matching base and layer frame")
	}
	w, h := v.Size.X, v.Size.Y
	if w < 2 || h < 2 || w > math.MaxInt/4/h {
		return nil, errors.New("minimap target exceeds drawable dimensions")
	}
	edge := v.Section.FittedEdges()
	initial := v.Section.Fitted == (Edges{})
	base := mappedPlane{projection: sampler.base.prepare(planeLayout{v.Size, v.Frame.render, v.Frame.render, edge, true, true}), factor: 1, base: v.Base}
	var overlays [len(v.Frame.layers)]mappedPlane
	count := 0
	fog := -1
	var enabled [4]bool
	switch v.Mode {
	case -1:
		enabled = [4]bool{false, false, true, true}
	case 0:
		enabled = [4]bool{true, false, true, true}
	case 1:
		enabled = [4]bool{false, true, true, true}
	case 2:
		enabled = [4]bool{true, false, false, true}
	case 3:
		enabled = [4]bool{true, true, true, true}
	default:
		return nil, errors.New("unknown minimap layer visibility")
	}
	for i, show := range enabled {
		l := v.Frame.layers[i]
		if !show || l.generation == 0 {
			continue
		}
		extent := v.Frame.grid
		if initial {
			extent = image.Pt(1, 1)
		}
		linear := v.Linear && (i == 1 || i == 2)
		table := &sampler.nearest
		if linear {
			table = &sampler.linear
		}
		plane := mappedPlane{projection: table.prepare(planeLayout{v.Size, extent, v.Frame.texture, edge, linear, false}), factor: 1, layer: l.rows}
		if i == 3 {
			plane.factor = float64(v.Frame.flashFactor)
		}
		if i == 2 {
			fog = count
		}
		overlays[count] = plane
		count++
	}

	rect := image.Rect(0, 0, w-1, h-1)
	if out == nil || out.Rect != rect || out.Stride != rect.Dx()*4 || len(out.Pix) != rect.Dx()*rect.Dy()*4 {
		out = image.NewNRGBA(rect)
	}
	last := &sampler.last
	if last.holds(v, out) {
		for _, cell := range last.cells {
			x, y := int(cell)%w, int(cell)/w
			out.SetNRGBA(x-1, y-1, compositePixel(&base, overlays[:count], fog, x, y))
		}
		last.sample = v
		return out, nil
	}
	last.out, last.cells = nil, last.cells[:0]
	var flash *mappedPlane
	if v.Frame.layers[3].generation != 0 && int64(w)*int64(h) <= math.MaxInt32 {
		flash = &overlays[count-1]
	}
	for y := 1; y < h; y++ {
		for x := 1; x < w; x++ {
			if !initial {
				fx := float32(x) / float32(w)
				fy := float32(y) / float32(h)
				u := edge.Left + fx*(edge.Right-edge.Left)
				z := edge.Top + fy*(edge.Bottom-edge.Top)
				req := v.Section.Requested
				if u < req.Left || u > req.Right || z < req.Top || z > req.Bottom {
					out.SetNRGBA(x-1, y-1, color.NRGBA{A: 255})
					continue
				}
			}
			out.SetNRGBA(x-1, y-1, compositePixel(&base, overlays[:count], fog, x, y))
			if flash != nil && flash.layer[flash.ys[y].lo][flash.xs[x].lo].A != 0 {
				last.cells = append(last.cells, int32(y*w+x))
			}
		}
	}
	if int64(w)*int64(h) <= math.MaxInt32 {
		last.out, last.sample = out, v
	}
	return out, nil
}
