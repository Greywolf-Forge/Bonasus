package presentation

import (
	"errors"
	"image"
	"math"
)

type MinimapFog struct {
	size                          image.Point
	wrapX, wrapY                  bool
	remembered, minimapRemembered float32
	mode                          FogOfWarMode
	source                        []byte
	alpha                         []float32
	prepared                      bool
	dirty                         bool
}

func NewMinimapFog(size image.Point, wx, wy bool, remembered, dark float32) (*MinimapFog, error) {
	if size.X <= 0 || size.Y <= 0 || size.Y > math.MaxInt/16/size.X || !(remembered >= 0 && remembered <= 1 && dark >= 0 && dark <= 1) {
		return nil, errors.New("invalid SDK fog geometry or visibility define")
	}
	return &MinimapFog{size: size, wrapX: wx, wrapY: wy, remembered: remembered, minimapRemembered: dark, source: make([]byte, size.X*size.Y), dirty: true}, nil
}
func (f *MinimapFog) Set(raw uint32, value byte) error {
	stride := uint64(f.size.X) * 4
	x, y := uint64(raw)%stride, uint64(raw)/stride
	if value > 2 || x%4 != 0 || y%4 != 0 || y >= uint64(f.size.Y)*4 {
		return errors.New("SDK fog index does not identify a complete 4x4 cell block")
	}
	idx := int(y/4)*f.size.X + int(x/4)
	if f.source[idx] != value {
		f.source[idx] = value
		f.prepared = false
		f.dirty = true
	}
	return nil
}
func (f *MinimapFog) Dirty() bool       { return f.dirty }
func (f *MinimapFog) Size() image.Point { return f.size }
func (f *MinimapFog) Mode() FogOfWarMode {
	if f == nil {
		return FogOfWarUnexplored
	}
	return f.mode
}
func (f *MinimapFog) SetMode(mode FogOfWarMode) {
	if f == nil || f.mode == mode {
		return
	}
	f.mode = mode
	f.prepared = false
	f.dirty = true
}

func (f *MinimapFog) Publish(write func(int, int, float32) error) error {
	if !f.dirty {
		return nil
	}
	if err := f.WriteCurrent(write); err != nil {
		return err
	}
	f.dirty = false
	return nil
}

func (f *MinimapFog) WriteCurrent(write func(int, int, float32) error) error {
	if !f.prepared {
		f.prepare()
	}
	for y := range f.size.Y {
		for x := range f.size.X {
			if err := write(x, y, f.alpha[y*f.size.X+x]); err != nil {
				return err
			}
		}
	}
	return nil
}

func (f *MinimapFog) prepare() {
	if f.alpha == nil {
		f.alpha = make([]float32, len(f.source))
	}
	if f.mode == FogOfWarOff {
		clear(f.alpha)
		f.prepared = true
		return
	}
	w, h := 4*f.size.X, 4*f.size.Y
	visLevel := float32(1)
	if f.mode == FogOfWarNoVis {
		visLevel = f.remembered
	}
	levels := [3]float32{0, f.remembered, visLevel}
	at := func(x, y int) byte {
		return f.source[(fogNeighbor(y, h, f.wrapY)/4)*f.size.X+fogNeighbor(x, w, f.wrapX)/4]
	}
	for y := range f.size.Y {
		for x := range f.size.X {
			var sum float32
			for col := range 4 {
				for row := range 4 {
					cx, cy := 4*x+col, 4*y+row
					s := at(cx, cy)
					value := levels[s]
					value += levels[at(cx, cy+1)]
					value += levels[at(cx, cy-1)]
					value += levels[at(cx-1, cy)]
					value += levels[at(cx+1, cy)]
					value = float32(value * float32(.2))
					if (s == 1 || f.mode == FogOfWarNoVis && s == 2) && value == f.remembered {
						value = f.minimapRemembered
					}
					sum += value
				}
			}
			f.alpha[y*f.size.X+x] = 1 - float32(sum*.0625)
		}
	}
	f.prepared = true
}

func (f *MinimapFog) Wrapping() (x, y bool) { return f.wrapX, f.wrapY }
