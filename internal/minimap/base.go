package minimap

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"slices"
	"sync/atomic"
)

const (
	tileWidth  = 128
	tileHeight = 64
)

type Base struct {
	size    image.Point
	columns int
	tiles   [][]byte
}

func newBase(img *image.NRGBA) *Base {
	size := img.Rect.Size()
	b := &Base{size: size, columns: (size.X + tileWidth - 1) / tileWidth}
	return b.with(img, image.Rectangle{Max: size})
}

func (b *Base) with(crop *image.NRGBA, at image.Rectangle) *Base {
	next := b
	for top := at.Min.Y / tileHeight * tileHeight; top < at.Max.Y; top += tileHeight {
		for left := at.Min.X / tileWidth * tileWidth; left < at.Max.X; left += tileWidth {
			bounds := image.Rect(left, top, min(left+tileWidth, b.size.X), min(top+tileHeight, b.size.Y))
			i := top/tileHeight*b.columns + left/tileWidth
			var old []byte
			if b.tiles != nil {
				old = b.tiles[i]
			}
			pix := changedTile(old, bounds, at, crop)
			if pix == nil {
				continue
			}
			if next == b {
				next = &Base{size: b.size, columns: b.columns, tiles: slices.Clone(b.tiles)}
				if b.tiles == nil {
					next.tiles = make([][]byte, b.columns*((b.size.Y+tileHeight-1)/tileHeight))
				}
			}
			next.tiles[i] = pix
		}
	}
	return next
}

func changedTile(old []byte, tile, at image.Rectangle, crop *image.NRGBA) []byte {
	part := tile.Intersect(at)
	stride := 4 * tile.Dx()
	width := 4 * part.Dx()
	dst := (part.Min.Y-tile.Min.Y)*stride + 4*(part.Min.X-tile.Min.X)
	src := (part.Min.Y-at.Min.Y)*crop.Stride + 4*(part.Min.X-at.Min.X)
	if old != nil {
		unchanged := true
		for y := range part.Dy() {
			a, b := src+y*crop.Stride, dst+y*stride
			if !bytes.Equal(crop.Pix[a:a+width], old[b:b+width]) {
				unchanged = false
				break
			}
		}
		if unchanged {
			return nil
		}
	}
	pix := make([]byte, stride*tile.Dy())
	if part != tile {
		copy(pix, old)
	}
	for range part.Dy() {
		copy(pix[dst:dst+width], crop.Pix[src:src+width])
		dst += stride
		src += crop.Stride
	}
	return pix
}

func (b *Base) Bounds() image.Rectangle { return image.Rectangle{Max: b.size} }
func (b *Base) ColorModel() color.Model { return color.NRGBAModel }
func (b *Base) At(x, y int) color.Color { return b.NRGBAAt(x, y) }
func (b *Base) NRGBAAt(x, y int) color.NRGBA {
	if x < 0 || y < 0 || x >= b.size.X || y >= b.size.Y {
		return color.NRGBA{}
	}
	col := x / tileWidth
	width := min(tileWidth, b.size.X-col*tileWidth)
	p := b.tiles[(y/tileHeight)*b.columns+col][4*((y%tileHeight)*width+x%tileWidth):]
	return color.NRGBA{R: p[0], G: p[1], B: p[2], A: p[3]}
}

type basePublication struct{ current atomic.Pointer[BaseRequest] }
type BaseRequest struct {
	region      *Region
	predecessor atomic.Pointer[BaseRequest]
	target      image.Point
	previous    atomic.Pointer[Base]
	completed   atomic.Pointer[Base]
}

func (s *Surface) HasBaseRequest() bool { return s.base.current.Load() != nil }

func (s *Surface) Drawing() bool {
	r := s.base.current.Load()
	return r != nil && r.completed.Load() == nil
}
func (s *Surface) RequestBase() *BaseRequest {
	r := &BaseRequest{target: s.render}
	r.previous.Store(s.Base())
	s.base.current.Store(r)
	return r
}
func (r *BaseRequest) Size() image.Point { return r.target }

func (r *BaseRequest) Publish(img *image.NRGBA) error {
	return PublishAll([]*BaseRequest{r}, img)
}

func PublishAll(targets []*BaseRequest, img *image.NRGBA) error {
	shared := make(map[*Base]*Base, 1)
	for _, r := range targets {
		if err := r.publish(img, shared); err != nil {
			return err
		}
	}
	return nil
}

func (r *BaseRequest) publish(img *image.NRGBA, shared map[*Base]*Base) error {
	base, err := r.incorporate(img, shared)
	if err != nil {
		return err
	}
	if !r.completed.CompareAndSwap(nil, base) {
		return errors.New("minimap readback already published")
	}
	r.predecessor.Store(nil)
	r.previous.Store(nil)
	return nil
}
func (s *Surface) Base() *Base {
	r := s.base.current.Load()
	if r == nil {
		return nil
	}
	if v := r.completed.Load(); v != nil {
		return v
	}
	if v := r.previous.Load(); v != nil {
		return v
	}

	return r.completed.Load()
}
