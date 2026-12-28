package minimap

import (
	"errors"
	"fmt"
	"image"
	"math"
	"math/bits"
	"slices"
	"sync/atomic"
	"unsafe"
)

type Pixel struct{ B, G, R, A uint8 }
type layer struct {
	rows       [][]Pixel
	generation uint64
}

type Surface struct {
	changed               image.Rectangle
	base                  basePublication
	grid, texture, render image.Point
	layers                [4]layer
	flash                 flashClock
	sharedFlashes         bool
	dirty                 bool
	shared                [4]bool
	writable              [4][]bool
	latest                atomic.Pointer[Frame]
	viewport              *Viewport
	publishedViewport     atomic.Pointer[Viewport]
}
type Frame struct {
	flashFactor           float32
	grid, texture, render image.Point
	layers                [4]layer
}

func (f *Frame) Grid() image.Point        { return f.grid }
func (f *Frame) TextureSize() image.Point { return f.texture }
func (f *Frame) RenderSize() image.Point  { return f.render }
func (f *Frame) Pixel(layer, x, y int) (Pixel, bool) {
	if f == nil || layer < 0 || layer >= len(f.layers) || x < 0 || y < 0 || x >= f.texture.X || y >= f.texture.Y {
		return Pixel{}, false
	}
	return f.layers[layer].rows[y][x], true
}
func (f *Frame) Generation(layer int) uint64 {
	if f == nil || layer < 0 || layer >= len(f.layers) {
		return 0
	}
	return f.layers[layer].generation
}

func (f *Frame) samePixels(g *Frame) bool {
	if f.grid != g.grid || f.texture != g.texture || f.render != g.render {
		return false
	}
	for i := range f.layers {
		a, b := f.layers[i], g.layers[i]
		if a.generation != b.generation || unsafe.SliceData(a.rows) != unsafe.SliceData(b.rows) {
			return false
		}
	}
	return true
}
func (s *Surface) Grid() image.Point { return s.grid }
func (s *Surface) Latest() *Frame    { return s.latest.Load() }
func (s *Surface) Seal() *Frame {
	if s.viewport != s.publishedViewport.Load() {
		s.publishedViewport.Store(s.viewport)
	}
	prev := s.latest.Load()
	if prev != nil && !s.dirty {
		return prev
	}
	s.dirty = false
	f := &Frame{flashFactor: s.flash.factor, grid: s.grid, texture: s.texture, render: s.render, layers: s.layers}
	for i := range s.shared {
		s.shared[i] = true
	}
	s.latest.Store(f)
	return f
}

type Batch struct {
	surface  *Surface
	before   *Frame
	flash    flashClock
	changed  image.Rectangle
	viewport *Viewport
}

func (s *Surface) BeginBatch() Batch {
	s.sharedFlashes = true
	return Batch{s, s.Seal(), s.flash, s.changed, s.viewport}
}
func (b Batch) Finish(commit bool) {
	if commit {
		b.surface.Seal()
		return
	}
	b.surface.viewport = b.viewport
	b.surface.flash = b.flash
	b.surface.changed = b.changed
	b.surface.sharedFlashes = true
	b.surface.layers = b.before.layers
	b.surface.dirty = false
	for i := range b.surface.shared {
		b.surface.shared[i] = true
	}
}
func New(grid, render image.Point) (*Surface, error) {
	if grid.X <= 0 || grid.Y <= 0 || render.X <= 0 || render.Y <= 0 {
		return nil, errors.New("minimap requires positive SDK grid and render dimensions")
	}
	pow := func(n int) int {
		if n > math.MaxInt/4 {
			return 0
		}
		return 1 << bits.Len(uint(2*n-1))
	}
	w, h := pow(grid.X), pow(grid.Y)
	if w == 0 || h == 0 || h > math.MaxInt/16/w {
		return nil, errors.New("minimap layer extents exceed addressable memory")
	}
	s := &Surface{flash: flashClock{factor: 1}, grid: grid, texture: image.Pt(w, h), render: render}

	zero, fog := make([]Pixel, w), make([]Pixel, w)
	for x := range 2 * grid.X {
		fog[x].A = 255
	}
	for i := range s.layers {
		rows := make([][]Pixel, h)
		for y := range rows {
			rows[y] = zero
			if i == 2 && y < 2*grid.Y {
				rows[y] = fog
			}
		}
		s.layers[i].rows = rows
		s.writable[i] = make([]bool, grid.Y)
	}
	s.layers[2].generation = uint64(grid.X) * uint64(grid.Y)
	return s, nil
}

func (s *Surface) write(layer, x, y int, pixel Pixel) error {
	if x < 0 || y < 0 || x >= s.grid.X || y >= s.grid.Y {
		return fmt.Errorf("minimap plot (%d,%d) outside %v", x, y, s.grid)
	}
	l := &s.layers[layer]
	if l.generation == math.MaxUint64 {
		return errors.New("minimap layer generation exhausted")
	}

	l.generation++
	s.dirty = true
	bottom, right := y+s.grid.Y, x+s.grid.X
	top, low := l.rows[y], l.rows[bottom]
	if s.shared[layer] || !s.writable[layer][y] {
		if top[x] == pixel && top[right] == pixel && low[x] == pixel && low[right] == pixel {
			return nil
		}
		if s.shared[layer] {
			l.rows = slices.Clone(l.rows)
			clear(s.writable[layer])
			s.shared[layer] = false
		}
		w := s.texture.X
		pair := make([]Pixel, w*2)
		copy(pair[:w], top)
		copy(pair[w:], low)
		top, low = pair[:w:w], pair[w:]
		l.rows[y], l.rows[bottom] = top, low
		s.writable[layer][y] = true
	}
	top[x], top[right] = pixel, pixel
	low[x], low[right] = pixel, pixel
	return nil
}

func (s *Surface) SetColor(mode, x, y int, rgba [4]float32, alpha float32) error {
	if mode < 0 || mode > 3 {
		return fmt.Errorf("minimap color mode %d outside SDK enum", mode)
	}
	valid := func(v float32) bool { return v >= 0 && v <= 1 }
	if !valid(alpha) {
		return errors.New("minimap opacity outside the normalized color domain")
	}
	pixel, err := colorPixel(rgba)
	if err != nil {
		return err
	}
	pixel.A = min(pixel.A, uint8(float32(alpha*255)))
	physical := 0
	if mode == 1 {
		physical = 1
	}
	return s.write(physical, x, s.grid.Y-1-y, pixel)
}

func colorPixel(rgba [4]float32) (Pixel, error) {
	for _, v := range rgba {
		if !(v >= 0 && v <= 1) {
			return Pixel{}, errors.New("non-normalized SDK minimap color")
		}
	}

	byteOf := func(v float32) uint8 { return uint8(float32(v * 255)) }
	return Pixel{byteOf(rgba[2]), byteOf(rgba[1]), byteOf(rgba[0]), byteOf(rgba[3])}, nil
}

func (s *Surface) SetFog(x, y int, alpha float32) error {
	if !(alpha >= 0 && alpha <= 1) {
		return errors.New("fog alpha outside normalized byte domain")
	}
	return s.write(2, x, y, Pixel{A: uint8(float32(alpha * 255))})
}
