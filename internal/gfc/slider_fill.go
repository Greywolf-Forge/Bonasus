package gfc

import (
	"fmt"
	"math"
)

type SliderFill uint8

const (
	SliderFillNone SliderFill = iota
	SliderFillUp
	SliderFillDown
	SliderFillAll
)

type SliderTrackPass struct {
	Filled bool

	Clip *Rect
}
type SliderTrackPaint struct {
	Draw   Rect
	Passes []SliderTrackPass
}

func (s ScreenSlider) TrackPaint(raw int32, fill SliderFill, inverted bool) (SliderTrackPaint, error) {
	if fill > SliderFillAll {
		return SliderTrackPaint{}, fmt.Errorf("unknown slider fill mode %d", fill)
	}

	m := s.Metrics.TrackBorderMargin
	x, y := int64(s.track.X)+int64(m[0]), int64(s.track.Y)+int64(m[1])
	width := int64(s.track.Width) - int64(m[0]) - int64(m[2])
	height := int64(s.track.Height) - int64(m[1]) - int64(m[3])
	for _, n := range []int64{x, y, width, height, x + width - 1, y + height - 1} {
		if n < math.MinInt32 || n > math.MaxInt32 {
			return SliderTrackPaint{}, fmt.Errorf("slider fill inset outside native coordinates")
		}
	}
	d := Rect{int32(x), int32(y), int32(width), int32(height)}
	p := SliderTrackPaint{Draw: d}
	if width <= 0 || height <= 0 {
		return p, nil
	}
	if fill == SliderFillNone || fill == SliderFillAll {
		p.Passes = []SliderTrackPass{{Filled: fill == SliderFillAll}}
		return p, nil
	}
	start, size := s.hit.X, s.hit.Width
	if s.Vertical {
		start, size = s.hit.Y, s.hit.Height
	}
	if size <= 0 {
		return p, fmt.Errorf("slider fill has an empty hit track")
	}
	cut := int64(start) + max(0, min(int64(raw), int64(size)-1))
	firstFilled := (fill == SliderFillUp) != inverted

	if cut <= int64(start) {
		p.Passes = []SliderTrackPass{{Filled: !firstFilled}}
		return p, nil
	}
	if cut >= int64(start)+int64(size)-1 {
		p.Passes = []SliderTrackPass{{Filled: firstFilled}}
		return p, nil
	}

	first, second := d, d
	if s.Vertical {
		first.Height = int32(max(0, min(int64(d.Height), cut+1-int64(d.Y))))
		second.Y = d.Y + first.Height
		second.Height = d.Height - first.Height
	} else {
		first.Width = int32(max(0, min(int64(d.Width), cut+1-int64(d.X))))
		second.X = d.X + first.Width
		second.Width = d.Width - first.Width
	}
	if first.Width > 0 && first.Height > 0 {
		p.Passes = append(p.Passes, SliderTrackPass{Filled: firstFilled, Clip: &first})
	}
	if second.Width > 0 && second.Height > 0 {
		p.Passes = append(p.Passes, SliderTrackPass{Filled: !firstFilled, Clip: &second})
	}
	return p, nil
}
