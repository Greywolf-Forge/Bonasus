package gfc

import (
	"fmt"
	"math"
)

func (s ScreenSlider) PreferredBox() (Rect, error) { return s.layout() }

func (s ScreenSlider) InControlAllocation(box Rect, fixed bool) (ScreenSlider, error) {
	if box.Width <= 0 || box.Height <= 0 || s.Minimum > s.Maximum || s.Length < 0 {
		return s, fmt.Errorf("invalid source slider allocation or range")
	}
	a, c := 0, 1
	if s.Vertical {
		a, c = 1, 0
	}
	m := s.Metrics
	g := [2]int64{int64(m.Grip[0]), int64(m.Grip[1])}
	extent := [2]int64{int64(box.Width), int64(box.Height)}
	for i := range extent {
		if extent[i]-int64(m.Margin[i])-int64(m.Margin[i+2]) <= 0 {
			return s, fmt.Errorf("source slider allocation is exhausted by its margins")
		}
	}
	get := func(v [4]int, i int) int64 { return int64(v[i]) }
	logicalA := g[a] - get(m.GripInset, a) - get(m.GripInset, a+2)
	logicalC := g[c] - get(m.GripInset, c) - get(m.GripInset, c+2)
	if logicalA <= 0 || logicalC <= 0 {
		return s, fmt.Errorf("source slider grip inset removes its logical extent")
	}
	n := max(extent[a]-get(m.Margin, a)-get(m.Margin, a+2),
		g[a]+get(m.TrackMargin, a)+get(m.TrackMargin, a+2)+get(m.TrackGripMargin, a)+get(m.TrackGripMargin, a+2))
	left := max(0, logicalA/2-int64(m.GripOffset[a]))
	right := max(0, logicalA-1-logicalA/2+int64(m.GripOffset[a]))
	extraLeft := max(0, left-get(m.TrackGripMargin, a))
	extraRight := max(0, right-get(m.TrackGripMargin, a+2))
	length := int64(s.Length)
	if fixed {
		length = max(1, max(1, length)-get(m.TrackGripMargin, a)-get(m.TrackGripMargin, a+2))
	} else {
		length = max(1, n-get(m.TrackMargin, a)-get(m.TrackMargin, a+2))
		length = max(1, max(1, length-extraLeft-extraRight)-get(m.TrackGripMargin, a)-get(m.TrackGripMargin, a+2))
	}
	thin := max(1, int64(m.Thickness)-get(m.TrackGripMargin, c)-get(m.TrackGripMargin, c+2))
	logicalCross := get(m.TrackGripMargin, c) + thin/2 - logicalC/2 - int64(m.GripOffset[c])
	unionLo := min(get(m.TrackGripMargin, c), logicalCross)
	unionHi := max(get(m.TrackGripMargin, c)+thin-1, logicalCross+logicalC-1)
	shift := get(m.Margin, c) + (extent[c]-get(m.Margin, c)-get(m.Margin, c+2))/2 - (unionHi-unionLo+1)/2 - unionLo
	rect := func(axis, cross, width, height int64) (Rect, error) {
		for _, x := range []int64{axis, cross, width, height, axis + width - 1, cross + height - 1} {
			if x < math.MinInt32 || x > math.MaxInt32 {
				return Rect{}, fmt.Errorf("source slider geometry outside native coordinates")
			}
		}
		if s.Vertical {
			return Rect{int32(cross), int32(axis), int32(height), int32(width)}, nil
		}
		return Rect{int32(axis), int32(cross), int32(width), int32(height)}, nil
	}
	start := extraLeft + get(m.TrackGripMargin, a)
	cross := get(m.TrackGripMargin, c) + shift
	var err error
	s.hit, err = rect(start, cross, length, thin)
	if err != nil {
		return s, err
	}
	s.track, err = rect(start-get(m.TrackGripMargin, a), cross-get(m.TrackGripMargin, c),
		length+get(m.TrackGripMargin, a)+get(m.TrackGripMargin, a+2),
		thin+get(m.TrackGripMargin, c)+get(m.TrackGripMargin, c+2))
	if err != nil {
		return s, err
	}
	s.grip, err = rect(-logicalA/2+int64(m.GripOffset[a])+left-get(m.GripInset, a),
		logicalCross+shift-get(m.GripInset, c), g[a], g[c])
	if err != nil {
		return s, err
	}

	if !fixed {
		s.Length = int32(length)
	}
	s.pixelLimit, s.pixelLimitSet = 1, true
	if s.Length >= 1 {
		s.pixelLimit = s.Length - 1
	}
	axisStart := int64(s.grip.X)
	if s.Vertical {
		axisStart = int64(s.grip.Y)
	}
	if axisStart+int64(s.pixelLimit)+g[a]-1 > math.MaxInt32 {
		return s, fmt.Errorf("source slider travel outside native coordinates")
	}
	return s, nil
}
