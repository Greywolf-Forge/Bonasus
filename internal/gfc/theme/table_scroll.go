// SPDX-License-Identifier: MIT
package theme

import (
	"fmt"
	"math"
)

type TableScrollMetrics struct {
	Scroll                   [2]int32
	BarArrows                [2][2]ScrollArrow
	NoArrows                 [2]bool
	BarMiddle                [2]ScrollMiddle
	BarBlockLineCount        [2]uint32
	BarPreferred, BarMinimum [2][2]int32
}

func (s Style) scrollSize(key string) (out [2]int32, err error) {
	if s.registry == nil {
		return out, fmt.Errorf("Scroll size requires the mounted theme")
	}
	raw, err := s.registry.resolve(s.Name, key)
	if err != nil {
		return out, err
	}
	values, err := vector(raw, "GSize", 2)
	if err != nil {
		return out, err
	}
	for i, value := range values {
		n, e := integer(value)
		if e != nil || n < 0 || n > math.MaxInt32 {
			return out, fmt.Errorf("invalid Scroll owner size %s", key)
		}
		out[i] = int32(n)
	}
	return out, nil
}

func (s Style) TableScrollMetrics() (m TableScrollMetrics, err error) {
	m.Scroll, err = s.scrollSize("GFC_Control_Table_Size_Scroll")
	if err != nil {
		return
	}
	for axis, key := range []string{"HScroll", "VScroll"} {
		bar, e := s.reference("GFC_Control_Table_StyleId_" + key)
		if e != nil {
			return m, e
		}
		if e = m.loadBar(axis, bar); e != nil {
			return m, e
		}
	}
	return
}

func (m *TableScrollMetrics) loadBar(axis int, bar Style) (e error) {
	if !m.NoArrows[axis] {
		m.BarPreferred[axis], m.BarMinimum[axis], e = bar.staticEditBarQueries(axis == 1)
		if e != nil {
			return e
		}
		m.BarArrows[axis], e = bar.scrollArrows(axis == 1)
		if e != nil {
			return e
		}
	}
	m.BarBlockLineCount[axis], e = bar.scrollBlockLineCount()
	if e != nil {
		return e
	}
	m.BarMiddle[axis], e = bar.scrollMiddle(axis == 1)
	return e
}

func (m TableScrollMetrics) ValidatePaintLayers(axis int) error {
	if axis < 0 || axis > 1 {
		return fmt.Errorf("invalid Scroll paint axis %d", axis)
	}
	prefix := "H"
	if axis == 1 {
		prefix = "V"
	}
	middleStates := []string{"Default", "Rollover", "Press", "Disable", "Winoff", "WinoffRollover", "WinoffPress", "WinoffDisable"}
	for _, state := range middleStates {
		if _, err := m.BarMiddle[axis].Style.BitmapLayers("GFC_CtrlTheme_Bitmap_Control_Scroll_Skin_" + prefix + "Shaft_" + state); err != nil {
			return fmt.Errorf("Scroll %sShaft %s: %w", prefix, state, err)
		}
	}
	styles := []Style{m.BarMiddle[axis].GripStyle, m.BarArrows[axis][0].Style, m.BarArrows[axis][1].Style}
	if m.NoArrows[axis] {
		styles = styles[:1]
	}
	for i, style := range styles {
		backgrounds, err := style.ButtonBackgrounds()
		if err != nil {
			return fmt.Errorf("Scroll %s skin %d: %w", prefix, i, err)
		}
		states := middleStates
		if i != 0 {
			states = []string{"Default", "Rollover", "Press", "Disable", "Winoff", "WinoffDisable"}
		}
		for _, state := range states {
			if _, err := backgrounds.Resolve(state, state == "Rollover"); err != nil {
				return fmt.Errorf("Scroll %s skin %d %s: %w", prefix, i, state, err)
			}
		}
	}
	return nil
}
