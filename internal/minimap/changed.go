package minimap

import (
	"errors"
	"image"
)

type Region struct {
	Left, Right, Top, Bottom float32
	Raster, Clear            image.Rectangle
}

func (s *Surface) MarkPlot(x, y int) error {
	if x < 0 || x >= s.grid.X || y < 0 || y >= s.grid.Y {
		return errors.New("minimap invalidation outside SDK plot grid")
	}
	s.changed = s.changed.Union(image.Rect(x, y, x+1, y+1))
	return nil
}
func (s *Surface) PendingPlots() image.Rectangle { return s.changed }
func (s *Surface) DiscardChanged()               { s.changed = image.Rectangle{} }

func (s *Surface) RequestChanged() (*BaseRequest, error) {
	if s.changed.Empty() {
		return nil, nil
	}
	region, e := changedRegion(s.changed, s.grid, s.render)
	if e != nil {
		return nil, e
	}
	prior := s.base.current.Load()
	if prior == nil {
		return nil, errors.New("partial minimap needs its initialized scene base")
	}
	v := &BaseRequest{target: s.render, region: &region}
	v.previous.Store(s.Base())
	v.predecessor.Store(prior)
	s.base.current.Store(v)
	s.changed = image.Rectangle{}
	return v, nil
}

func changedRegion(b image.Rectangle, grid, size image.Point) (Region, error) {
	ratio := func(p, n int) float32 { return min(float32(1), max(float32(0), float32(float64(p)/float64(n)))) }
	r := Region{Left: ratio(b.Min.X-1, grid.X), Right: ratio(b.Max.X+1, grid.X), Top: ratio(b.Max.Y+1, grid.Y), Bottom: ratio(b.Min.Y-1, grid.Y)}
	w, h := float32(size.X), float32(size.Y)
	left, top := int(r.Left*w), int((1-r.Top)*h)
	r.Raster = image.Rect(left, top, left+int((r.Right-r.Left)*w), top+int((r.Top-r.Bottom)*h))
	r.Clear = image.Rect(left, top, int(r.Right*w), int((1-r.Bottom)*h))
	if r.Raster.Empty() || !r.Raster.In(image.Rectangle{Max: size}) {
		return Region{}, errors.New("changed minimap plots have no representable raster viewport")
	}
	return r, nil
}

func (r *BaseRequest) Region() (Region, bool) {
	if r.region == nil {
		return Region{}, false
	}
	return *r.region, true
}

func (r *BaseRequest) incorporate(img *image.NRGBA, shared map[*Base]*Base) (*Base, error) {
	if r.region == nil {
		if img == nil || img.Bounds() != (image.Rectangle{Max: r.target}) {
			return nil, errors.New("minimap readback has a different extent")
		}
		if shared[nil] == nil {
			shared[nil] = newBase(img)
		}
		return shared[nil], nil
	}
	if img == nil || img.Rect != (image.Rectangle{Max: r.region.Raster.Size()}) {
		return nil, errors.New("partial minimap readback has wrong dimensions")
	}
	prior := r.predecessor.Load()
	if prior == nil {
		return nil, errors.New("minimap crop already retired")
	}
	base := prior.completed.Load()
	if base == nil {
		return nil, errors.New("partial minimap arrived before the preceding camera")
	}
	if base.size != r.target {
		return nil, errors.New("partial minimap differs from the preceding extent")
	}
	if shared[base] == nil {
		shared[base] = base.with(img, r.region.Raster)
	}
	return shared[base], nil
}
