//go:build libgodot && linux && amd64 && cgo

package window

import "fmt"

func (s *scene) projectScrollBarCross(bar nodeRef, axis int, want int32) {
	if s.err != nil {
		return
	}
	if bar == nil || axis < 0 || axis > 1 || want < 0 {
		s.err = fmt.Errorf("invalid native Scroll bar/axis/cross extent")
		return
	}
	sides := [2]string{"padding_left", "padding_right"}
	mask := uint32(1<<0 | 1<<2)
	if axis == 0 {
		sides, mask = [2]string{"padding_top", "padding_bottom"}, 1<<1|1<<3
	}
	first := max(s.integer(bar, "get_theme_constant", sides[0]), 0)
	second := max(s.integer(bar, "get_theme_constant", sides[1]), 0)
	if s.err != nil {
		return
	}
	if first > int(want) || second > int(want)-first {
		s.err = fmt.Errorf("native Scroll padding exceeds source bar extent")
		return
	}
	inner := int(want) - first - second
	var margins [4]float32
	if axis == 0 {
		margins[1], margins[3] = float32(inner/2), float32(inner-inner/2)
	} else {
		margins[0], margins[2] = float32(inner/2), float32(inner-inner/2)
	}

	s.cloneStyleMargins(bar, "scroll", mask, margins)
}
