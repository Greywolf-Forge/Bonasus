package gfc

import (
	"errors"
	"math"

	"bonasusx5/internal/gfc/theme"
)

type ScreenSlider struct {
	Length, Minimum, Maximum, Value int32
	Vertical                        bool
	Metrics                         theme.SliderMetrics
	Style, GripStyle                theme.Style
	track, hit, grip                Rect
	pixelLimit                      int32
	pixelLimitSet                   bool
}

func (o *Owner) newSlider(s ScreenSlider) (ScreenWidget, error) {
	if s.Length < 0 {
		return ScreenWidget{}, errors.New("negative screen slider length")
	}

	s.Maximum = max(s.Minimum, s.Maximum)

	if o.lookupStyle == nil {
		return ScreenWidget{}, errors.New("screen slider needs the active theme")
	}
	st, err := o.lookupStyle("GFC_Control_StandardSlider_Style")
	if err != nil {
		return ScreenWidget{}, err
	}
	if st == nil {
		return ScreenWidget{}, errors.New("missing standard slider style")
	}
	s.Style = *st
	s.Metrics, s.GripStyle, err = st.SliderMetrics(s.Vertical)
	if err != nil {
		return ScreenWidget{}, err
	}
	bounds, err := s.layout()
	if err != nil {
		return ScreenWidget{}, err
	}
	return ScreenWidget{Kind: "Slider", Rect: bounds, Slider: &s}, nil
}

func (s *ScreenSlider) layout() (Rect, error) {
	a, c := 0, 1
	if s.Vertical {
		a, c = 1, 0
	}
	m := s.Metrics
	g, cross := m.Grip[a], m.Grip[c]
	logical := max(0, g-m.GripInset[a]-m.GripInset[a+2])
	steps := min(500, int(uint32(int64(s.Maximum)-int64(s.Minimum)+1)))
	pref := max(m.Default[a], g+m.TrackGripMargin[a]+m.TrackGripMargin[a+2]+steps)
	outer := pref + g - logical + 1 + m.Margin[a] + m.Margin[a+2]
	crossSize := max(cross, m.Thickness) + m.Margin[c] + m.Margin[c+2]
	orient := func(start, side, extent, thickness int) (Rect, error) {
		for _, v := range []int{start, side, extent, thickness, start + extent - 1, side + thickness - 1} {
			if v < math.MinInt32 || v > math.MaxInt32 {
				return Rect{}, errors.New("screen slider geometry outside native coordinates")
			}
		}
		if s.Vertical {
			return Rect{int32(side), int32(start), int32(thickness), int32(extent)}, nil
		}
		return Rect{int32(start), int32(side), int32(extent), int32(thickness)}, nil
	}
	bounds, err := orient(0, 0, outer, crossSize)
	if err != nil {
		return Rect{}, err
	}
	gripStart := m.Margin[a] + m.GripOffset[a]
	gripCross := m.Margin[c] + (max(cross, m.Thickness)-cross)/2 + m.GripOffset[c]
	s.grip, err = orient(gripStart, gripCross, g, cross)
	if err != nil {
		return Rect{}, err
	}
	trackStart := m.TrackOrigin(s.Vertical)
	trackCross := m.Margin[c] + (max(cross, m.Thickness)-m.Thickness)/2 + m.TrackMargin[c]
	length := int(s.Length)
	s.track, err = orient(trackStart, trackCross, length, m.Thickness)
	if err != nil {
		return Rect{}, err
	}
	s.hit, err = orient(trackStart+m.TrackGripMargin[a], trackCross+m.TrackGripMargin[c], max(0, length-m.TrackGripMargin[a]-m.TrackGripMargin[a+2]), max(0, m.Thickness-m.TrackGripMargin[c]-m.TrackGripMargin[c+2]))
	if err != nil {
		return Rect{}, err
	}
	if int64(gripStart)+int64(max(0, s.Length-1))+int64(g) > math.MaxInt32 {
		return Rect{}, errors.New("screen slider grip travel outside native coordinates")
	}
	return bounds, nil
}

func (s ScreenSlider) MinimumBox() [2]int {
	m := s.Metrics
	extent := m.Grip
	cross := 1
	if s.Vertical {
		cross = 0
	}
	extent[cross] = max(extent[cross], m.Thickness)
	for k := range extent {
		extent[k] += m.Margin[k] + m.Margin[k+2] + m.TrackMargin[k] + m.TrackMargin[k+2] + m.TrackGripMargin[k] + m.TrackGripMargin[k+2]
	}
	return extent
}

func (s ScreenSlider) InAllocation(box Rect) ScreenSlider {
	width, height := s.Metrics.ExplicitFootprint(s.Vertical, s.Length)
	if s.Vertical {
		delta := int32((int(box.Width) - width) / 2)
		s.track.X += delta
		s.hit.X += delta
		s.grip.X += delta
	} else {
		delta := int32((int(box.Height) - height) / 2)
		s.track.Y += delta
		s.hit.Y += delta
		s.grip.Y += delta
	}
	return s
}

func (s ScreenSlider) Track() Rect    { return s.track }
func (s ScreenSlider) HitTrack() Rect { return s.hit }
func (s ScreenSlider) Grip(raw int32) Rect {
	r := s.grip
	p := min(max(0, raw), s.travel())
	if s.Vertical {
		r.Y += p
	} else {
		r.X += p
	}
	return r
}
func (s ScreenSlider) travel() int32 {
	if s.pixelLimitSet {
		return s.pixelLimit
	}
	return max(0, s.Length-1)
}

func (s ScreenSlider) Pixel(value int32) int32 {
	if s.Maximum == s.Minimum {
		return 0
	}
	n := max(s.Minimum, min(value, s.Maximum))
	f := float32(int64(n)-int64(s.Minimum)) / float32(int64(s.Maximum)-int64(s.Minimum))
	p := float32(f * float32(s.travel()))
	return int32(min(int64(s.travel()), int64(float32(p+.5))))
}
func (s ScreenSlider) Stop(raw int32) int32 {
	p := max(0, min(raw, s.travel()))
	f := float32(p) / float32(max(1, s.travel()))
	n := float32(float32(f*float32(int64(s.Maximum)-int64(s.Minimum))) + float32(s.Minimum))
	half := float32(-.5)
	if n > 0 {
		half = .5
	}
	return int32(max(int64(s.Minimum), min(int64(s.Maximum), int64(float32(n+half)))))
}
func (s ScreenSlider) Press(raw, x, y int32) (pixel, anchor int32) {
	axis, lo, size := x, s.hit.X, s.hit.Width
	if s.Vertical {
		axis, lo, size = y, s.hit.Y, s.hit.Height
	}
	r := s.Grip(raw)
	p := int64(raw)
	if int64(x) < int64(r.X) || int64(x) >= int64(r.X)+int64(r.Width) || int64(y) < int64(r.Y) || int64(y) >= int64(r.Y)+int64(r.Height) {
		p = max(0, min(int64(s.travel()), int64(axis)-int64(lo)))
	}
	edge := max(int64(lo), min(int64(axis), int64(lo)+int64(size)-1))
	return int32(p), int32(max(int64(math.MinInt32), min(int64(math.MaxInt32), p-edge)))
}
func (s ScreenSlider) Drag(anchor, axis int32) int32 {
	return int32(max(0, min(int64(s.travel()), int64(anchor)+int64(axis))))
}
