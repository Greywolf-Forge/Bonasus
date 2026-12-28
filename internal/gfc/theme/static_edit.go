// SPDX-License-Identifier: MIT
package theme

import (
	"fmt"
	"math"
)

type StaticEditMetrics struct {
	View, Page               [4]int32
	Default, Scroll          [2]int32
	Characters, Lines        uint32
	BarArrows                [2][2]ScrollArrow
	BarMiddle                [2]ScrollMiddle
	BarBlockLineCount        [2]uint32
	BarPreferred, BarMinimum [2][2]int32
}

func (s Style) StaticEditMetrics() (m StaticEditMetrics, err error) {
	if s.registry == nil {
		return m, fmt.Errorf("StaticEdit requires the mounted theme")
	}
	for _, v := range []struct {
		key string
		out *[4]int32
	}{
		{"GFC_Control_Edit_Size_ViewMargin", &m.View},
		{"GFC_Control_Edit_Size_PageMargin", &m.Page},
	} {
		raw, e := s.registry.resolve(s.Name, v.key)
		if e != nil {
			return m, e
		}
		values, e := margin(raw)
		if e != nil {
			return m, e
		}
		for i, n := range values {
			if n > math.MaxInt32 {
				return m, fmt.Errorf("StaticEdit margin exceeds coordinates")
			}
			v.out[i] = int32(n)
		}
	}
	m.Default, err = s.scrollSize("GFC_Control_Edit_Size_Default")
	if err != nil {
		return
	}
	m.Characters, m.Lines, err = s.editCounts()
	if err != nil {
		return m, err
	}
	frame, e := s.reference("GFC_Control_Edit_StyleId_ScrollFrame")
	if e != nil {
		return m, e
	}
	table, e := frame.reference("GFC_Control_ScrollFrame_StyleId_Table")
	if e != nil {
		return m, e
	}
	bars, e := table.TableScrollMetrics()
	if e != nil {
		return m, e
	}
	m.Scroll, m.BarArrows, m.BarMiddle = bars.Scroll, bars.BarArrows, bars.BarMiddle
	m.BarBlockLineCount, m.BarPreferred, m.BarMinimum = bars.BarBlockLineCount, bars.BarPreferred, bars.BarMinimum
	return
}

func (m StaticEditMetrics) Margins() (out [4]int32) {
	for i := range out {
		out[i] = max(m.View[i], m.Page[i])
	}
	return
}

func (m StaticEditMetrics) Queries(inkX, lineHeight, maxWidth int32) (preferred, minimum [2]int32, err error) {
	return editQueries(m.Margins(), m.Default, m.Characters, m.Lines, inkX, lineHeight, maxWidth)
}

func editQueries(in [4]int32, defaultSize [2]int32, characters, lineCount uint32, inkX, lineHeight, maxWidth int32) (preferred, minimum [2]int32, err error) {
	if inkX < 0 || lineHeight <= 0 || maxWidth < 0 {
		return preferred, minimum, fmt.Errorf("invalid Edit font metrics")
	}
	chars, lines := int64(characters), int64(lineCount)
	if chars < 1 || chars > 50 {
		chars = 15
	}
	if lines < 1 || lines > 10 {
		lines = 3
	}
	x, y := int64(in[0])+int64(in[2]), int64(in[1])+int64(in[3])
	pref := [2]int64{max(int64(defaultSize[0]), chars*int64(inkX)+x), max(int64(defaultSize[1]), lines*int64(lineHeight)+y)}
	small := [2]int64{int64(maxWidth) + x, max(int64(defaultSize[1]), int64(lineHeight)+y)}
	for i := range 2 {
		if pref[i] < 0 || small[i] < 0 || pref[i] > math.MaxInt32 || small[i] > math.MaxInt32 {
			return preferred, minimum, fmt.Errorf("Edit queries exceed coordinates")
		}
		preferred[i] = int32(pref[i])
		minimum[i] = int32(small[i])
	}
	return
}

func (s Style) editCounts() (chars, lines uint32, err error) {
	for _, v := range []struct {
		key string
		out *uint32
	}{
		{"GFC_Control_Edit_Size_MaxCharCount", &chars},
		{"GFC_Control_Edit_Size_MaxLineCount", &lines},
	} {
		raw, e := s.registry.resolve(s.Name, v.key)
		if e != nil {
			return 0, 0, e
		}
		n, e := integer(raw)
		if e != nil || n < 0 || uint64(n) > math.MaxUint32 {
			return 0, 0, fmt.Errorf("invalid Edit count %s", v.key)
		}
		*v.out = uint32(n)
	}

	return chars, lines, nil
}
