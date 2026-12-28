package presentation

import (
	"errors"
	"image"
	"image/color"
	"slices"
	"sync"
	"sync/atomic"
)

var (
	ErrRetiredWorld  = errors.New("overview belongs to a retired world")
	ErrOldRevision   = errors.New("overview revision already published or superseded")
	ErrInvalidRaster = errors.New("overview must contain complete, non-empty rows")
)

type Exchange struct {
	writers sync.Mutex
	latest  atomic.Pointer[publication]
}

type publication struct {
	world    *World
	revision uint64
	raster   *raster
}

type World struct{ exchange *Exchange }

func (e *Exchange) BeginWorld() *World {
	e.writers.Lock()
	defer e.writers.Unlock()
	w := &World{exchange: e}
	e.latest.Store(&publication{world: w})
	return w
}

func (w *World) Close() {
	e := w.exchange
	e.writers.Lock()
	defer e.writers.Unlock()
	if current := e.latest.Load(); current != nil && current.world == w {
		e.latest.Store(nil)
	}
}

func (w *World) Publish(revision uint64, size image.Point, pixels []color.NRGBA) error {
	if size.X <= 0 || size.Y <= 0 || len(pixels)%size.X != 0 || len(pixels)/size.X != size.Y {
		return ErrInvalidRaster
	}
	e := w.exchange
	if current := e.latest.Load(); current == nil || current.world != w {
		return ErrRetiredWorld
	}

	snapshot := &raster{size: size, pixels: slices.Clone(pixels)}
	e.writers.Lock()
	defer e.writers.Unlock()
	current := e.latest.Load()
	if current == nil || current.world != w {
		return ErrRetiredWorld
	}
	if current.raster != nil && current.revision >= revision {
		return ErrOldRevision
	}
	e.latest.Store(&publication{world: w, revision: revision, raster: snapshot})
	return nil
}

type raster struct {
	size   image.Point
	pixels []color.NRGBA
}

func (r *raster) ColorModel() color.Model { return color.NRGBAModel }
func (r *raster) Bounds() image.Rectangle {
	return image.Rectangle{Max: r.size}
}
func (r *raster) At(x, y int) color.Color {
	if !image.Pt(x, y).In(r.Bounds()) {
		return color.NRGBA{}
	}
	return r.pixels[y*r.size.X+x]
}

type Viewport struct {
	source  *Exchange
	world   *World
	origin  image.Point
	pointer image.Point
}

func NewViewport(source *Exchange) *Viewport { return &Viewport{source: source} }

func (v *Viewport) read() *publication {
	p := v.source.latest.Load()
	var world *World
	if p != nil {
		world = p.world
	}
	if v.world != world {
		v.world = world
		v.origin = image.Point{}
	}
	return p
}

func (v *Viewport) Pan(delta image.Point) {
	if p := v.read(); p != nil && p.raster != nil {
		v.origin = v.origin.Add(delta)
	}
}

func (v *Viewport) MovePointer(position image.Point) { v.pointer = position }

type Frame struct {
	world    *World
	Revision uint64
	Raster   image.Image
	Origin   image.Point
	Pointer  image.Point
}

func (v *Viewport) Frame() Frame {
	p := v.read()
	f := Frame{Origin: v.origin, Pointer: v.pointer}
	if p != nil {
		f.world, f.Revision = p.world, p.revision
		if p.raster != nil {
			f.Raster = p.raster
		}
	}
	return f
}

func (f Frame) Hover() (image.Point, bool) {
	at := f.Pointer.Add(f.Origin)
	return at, f.Raster != nil && f.CurrentWorld() && at.In(f.Raster.Bounds())
}

func (f Frame) CurrentWorld() bool {
	if f.world == nil {
		return false
	}
	p := f.world.exchange.latest.Load()
	return p != nil && p.world == f.world
}
