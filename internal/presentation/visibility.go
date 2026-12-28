package presentation

import (
	"errors"
	"image"
	"math"
	"slices"
)

type FogOfWarMode uint8

const (
	FogOfWarUnexplored FogOfWarMode = iota
	FogOfWarOff
	FogOfWarNoVis
)

type Visibility struct {
	width, height, player, team int
	wrapX, wrapY                bool
	rememberedLight             float64
	mode                        FogOfWarMode
	states                      []byte
}

func NewVisibility(w, h, player, team int, wx, wy bool, rememberedLight float64, states []byte) (*Visibility, error) {
	if w < 1 || h < 1 || w > math.MaxInt/h || w*h != len(states) || player < 0 || team < 0 || math.IsNaN(rememberedLight) || math.IsInf(rememberedLight, 0) {
		return nil, errors.New("invalid SDK visibility plane")
	}
	for _, s := range states {
		if s > 2 {
			return nil, errors.New("unknown SDK plot visibility")
		}
	}
	return &Visibility{w, h, player, team, wx, wy, rememberedLight, FogOfWarUnexplored, slices.Clone(states)}, nil
}

func (v *Visibility) FogMode() FogOfWarMode {
	if v == nil {
		return FogOfWarUnexplored
	}
	return v.mode
}

func (v *Visibility) WithFogMode(mode FogOfWarMode) *Visibility {
	if v == nil || v.mode == mode {
		return v
	}
	next := *v
	next.mode = mode
	return &next
}

func (v *Visibility) Same(other *Visibility) bool {
	return v == other || v != nil && other != nil && v.width == other.width && v.height == other.height && v.player == other.player && v.team == other.team && v.wrapX == other.wrapX && v.wrapY == other.wrapY && v.rememberedLight == other.rememberedLight && v.mode == other.mode && slices.Equal(v.states, other.states)
}

func (v *Visibility) SameCapture(other *Visibility) bool {
	return v == other || v != nil && other != nil && v.width == other.width && v.height == other.height &&
		v.player == other.player && v.team == other.team && v.wrapX == other.wrapX && v.wrapY == other.wrapY
}
func (v *Visibility) Size() image.Point               { return image.Pt(v.width, v.height) }
func (v *Visibility) Perspective() (player, team int) { return v.player, v.team }
func (v *Visibility) Wrapping() (x, y bool)           { return v.wrapX, v.wrapY }
func (v *Visibility) Counts() (hidden, remembered, visible int) {
	counts := [3]int{}
	for _, state := range v.states {
		counts[state]++
	}
	return counts[0], counts[1], counts[2]
}
func (v *Visibility) AtPlot(x, y int) (state byte, ok bool) {
	if x < 0 || x >= v.width || y < 0 || y >= v.height {
		return 0, false
	}
	if v.mode == FogOfWarOff {
		return 2, true
	}
	return v.states[y*v.width+x], true
}

func (v *Visibility) SettledFog() (*image.NRGBA, error) {
	return v.fogTexture(v.mode == FogOfWarOff)
}

func (v *Visibility) CaptureFog() (*image.NRGBA, error) { return v.fogTexture(true) }
func (v *Visibility) fogTexture(full bool) (*image.NRGBA, error) {
	tw, err := fogDimension(v.width)
	if err != nil {
		return nil, err
	}
	th, err := fogDimension(v.height)
	if err != nil {
		return nil, err
	}
	if tw > math.MaxInt/4/th {
		return nil, errors.New("fog texture exceeds address space")
	}
	out := image.NewNRGBA(image.Rect(0, 0, tw, th))
	w, h := 4*v.width, 4*v.height
	visLight := 1.0
	if v.mode == FogOfWarNoVis {
		visLight = v.rememberedLight
	}
	intensities := [3]float64{0, v.rememberedLight, visLight}
	level := func(x, y int) float64 {
		x = fogNeighbor(x, w, v.wrapX)
		y = fogNeighbor(y, h, v.wrapY)
		return intensities[v.states[(v.height-1-y/4)*v.width+x/4]]
	}
	write := func(x, y int, value byte) {
		i := y*out.Stride + x*4
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = value, value, value, 255
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			value := byte(255)
			if !full {
				sum := level(x, y) + level(x, y+1) + level(x, y-1) + level(x-1, y) + level(x+1, y)

				value = byte(max(0, min(255, math.Trunc(sum*float64(float32(.2))*255))))
			}
			cx, cy := fogBorder(x, w, tw, v.wrapX), fogBorder(y, h, th, v.wrapY)
			write(x, y, value)
			if cx != x {
				write(cx, y, value)
			}
			if cy != y {
				write(x, cy, value)
			}
			if cx != x && cy != y {
				write(cx, cy, value)
			}
		}
	}
	return out, nil
}
func fogDimension(plots int) (int, error) {
	if plots <= 0 || plots > (math.MaxInt-23)/4 {
		return 0, errors.New("invalid fog texture dimensions")
	}
	n := 1
	for n < plots*4+23 {
		if n > math.MaxInt/2 {
			return 0, errors.New("fog backing exceeds address space")
		}
		n *= 2
	}
	return n, nil
}
func fogNeighbor(value, size int, wrap bool) int {
	if value < 0 {
		if wrap {
			return size - 1
		}
		return 0
	}
	if value >= size {
		if wrap {
			return 0
		}
		return size - 1
	}
	return value
}
func fogBorder(value, logical, backing int, wrap bool) int {
	if wrap {
		if value < 12 {
			return value + logical
		}
		if value >= logical-12 {
			return value - logical + backing
		}
	}
	return value
}
