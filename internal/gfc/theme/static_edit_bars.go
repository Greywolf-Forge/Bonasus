// SPDX-License-Identifier: MIT
package theme

import (
	"fmt"
	"math"
)

func (s Style) emptyButtonQueries() (q1, q2 [2]int32, err error) {
	border, err := s.ButtonBorder()
	if err != nil {
		return q1, q2, err
	}
	raw, err := s.registry.resolve(s.Name, "GFC_Control_Button_Size_ExtraMargin")
	if err != nil {
		return q1, q2, err
	}
	extra, err := margin(raw)
	if err != nil {
		return q1, q2, err
	}
	def, err := s.buttonDefault()
	if err != nil {
		return q1, q2, err
	}
	for axis := range 2 {
		n := int64(border[axis]) + int64(border[axis+2]) + int64(extra[axis]) + int64(extra[axis+2])
		if n < 0 || n > math.MaxInt32 {
			return q1, q2, fmt.Errorf("empty arrow query outside ordinary coordinates")
		}
		q2[axis] = int32(n)
		q1[axis] = max(q2[axis], def[axis])
	}
	return
}

func (s Style) staticEditBarQueries(vertical bool) (q1, q2 [2]int32, err error) {
	axis, prefix, first, last := 0, "H", "LeftButton", "RightButton"
	if vertical {
		axis, prefix, first, last = 1, "V", "UpButton", "DownButton"
	}
	number := func(key string) (int64, error) {
		raw, e := s.registry.resolve(s.Name, "GFC_Control_Scroll_Size_"+key)
		if e != nil {
			return 0, e
		}
		n, e := integer(raw)
		if e != nil || n < 0 || int64(n) > math.MaxInt32 {
			return 0, fmt.Errorf("invalid ordinary Scroll %s", key)
		}
		return int64(n), nil
	}
	thick, e := number(prefix + "Default")
	if e != nil {
		return q1, q2, e
	}
	grip, e := number(prefix + "GripLength")
	if e != nil {
		return q1, q2, e
	}
	a, e := s.reference("GFC_Control_Scroll_StyleId_" + first)
	if e != nil {
		return q1, q2, e
	}
	b, e := s.reference("GFC_Control_Scroll_StyleId_" + last)
	if e != nil {
		return q1, q2, e
	}
	a1, a2, e := a.emptyButtonQueries()
	if e != nil {
		return q1, q2, e
	}
	b1, b2, e := b.emptyButtonQueries()
	if e != nil {
		return q1, q2, e
	}
	for query, out := range []*[2]int32{&q1, &q2} {
		av, bv, g := a1, b1, grip
		if query == 1 {
			av, bv, g = a2, b2, 0
		}
		along := g + int64(av[axis]) + int64(bv[axis])
		across := max(thick, int64(av[1-axis]), int64(bv[1-axis]))
		if along > math.MaxInt32 || across > math.MaxInt32 {
			return q1, q2, fmt.Errorf("Scroll query exceeds ordinary coordinates")
		}
		out[axis], out[1-axis] = int32(along), int32(across)
	}
	return
}

func (m StaticEditMetrics) FullQueries(inkX, lineHeight, maxWidth int32, horizontal, vertical bool) (q1, q2 [2]int32, err error) {
	q1, q2, err = m.Queries(inkX, lineHeight, maxWidth)
	if err != nil {
		return
	}
	for query, out := range []*[2]int32{&q1, &q2} {
		bars := m.BarPreferred
		if query == 1 {
			bars = m.BarMinimum
		}
		h, v := [2]int32{}, [2]int32{}
		if horizontal {
			h = bars[0]
		}
		if vertical {
			v = bars[1]
		}
		x := max(int64(out[0])+int64(v[0]), int64(h[0]), int64(v[0]))
		y := max(int64(out[1])+int64(h[1]), int64(h[1])+int64(v[1]))
		if x > math.MaxInt32 || y > math.MaxInt32 {
			return q1, q2, fmt.Errorf("full StaticEdit query exceeds ordinary coordinates")
		}
		*out = [2]int32{int32(x), int32(y)}
	}
	return
}
