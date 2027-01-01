// SPDX-License-Identifier: MIT
package theme

import (
	"errors"
	"fmt"
	"slices"
)

type ScrollPanelMetrics struct {
	Frame, Table Style
	Insets       [4]int32
	Bars         TableScrollMetrics
	Barless      bool
	Hidden       [2]bool
	BottomRight  Style
	CornerBorder PanelTitleGeometry

	Inner []PanelLayer
}

func (s Style) ScrollPanelMetrics() (m ScrollPanelMetrics, err error) {
	if s.registry == nil {
		return m, fmt.Errorf("ScrollPanel client requires the mounted theme")
	}
	if m.Frame, m.Inner, err = s.scrollPanelReceiver(); err != nil {
		return m, err
	}
	for _, p := range [][2]string{
		{"GFC_Control_Renderer_Control", "GFC_CtrlTheme_Bitmap_Control_ScrollFrame_Renderer_Control"},
		{"GFC_Control_Update_ChildLayout", "GFC_CtrlTheme_Bitmap_Control_ScrollFrame_Update_ChildLayout"},
		{"GFC_Control_ScrollFrame_Child_Table", "GFC_CtrlTheme_Bitmap_Control_ScrollFrame_Child_Table"},
	} {
		if err = m.Frame.scrollClientSymbol(p[0], p[1]); err != nil {
			return m, err
		}
	}
	if err = m.Frame.scrollClientFlag("GFC_Control_ScrollFrame_Flag_NoBorder", "GScrollFrameCtrl", "GFC_CF_SCROLLFRAME_NOBORDER"); err != nil {
		return m, err
	}
	m.Table, err = m.Frame.reference("GFC_Control_ScrollFrame_StyleId_Table")
	if err != nil {
		return m, err
	}
	if err = m.Table.scrollClientSymbol("GFC_Control_Renderer_Control", "GFC_CtrlTheme_Bitmap_Control_Table_Renderer_Control"); err != nil {
		return m, err
	}

	for _, part := range []string{"OuterBorder", "InnerBorder", "HScroll", "VScroll", "LTCorner", "RTCorner", "LBCorner", "RBCorner"} {
		if err = m.Table.scrollClientSymbol("GFC_Control_Table_Child_"+part, "GFC_CtrlTheme_Bitmap_Control_Table_Child_"+part); err != nil {
			return m, err
		}
	}
	size, err := m.Table.scrollSize("GFC_Control_Table_Size_Scroll")
	if err != nil {
		return m, err
	}
	m.Barless = size == [2]int32{}
	m.Bars.Scroll = size
	for axis, part := range []string{"HScroll", "VScroll"} {
		var bar Style
		bar, err = m.Table.reference("GFC_Control_Table_StyleId_" + part)
		if err != nil {
			return m, err
		}
		if m.Barless {
			m.Hidden[axis] = true
			if err = bar.scrollClientEmptyBorder(); err != nil {
				return m, err
			}
			continue
		}
		for _, provider := range [][2]string{
			{"GFC_Control_Renderer_Control", "GFC_CtrlTheme_Bitmap_Control_Scroll_Renderer_Control"},
			{"GFC_Control_Update_ChildLayout", "GFC_CtrlTheme_Bitmap_Control_Scroll_Update_ChildLayout"},
		} {
			if err = bar.scrollClientSymbol(provider[0], provider[1]); err != nil {
				return m, err
			}
		}
		m.Hidden[axis], m.Bars.NoArrows[axis], err = bar.scrollChildren(axis)
		if err != nil {
			return m, err
		}
		if !m.Hidden[axis] {
			if err = m.Bars.loadBar(axis, bar); err != nil {
				return m, err
			}
		}
	}
	if err = m.Table.scrollClientToggle("GFC_Control_Table_Flag_NoInnerBorder", "GTableCtrl", "GFC_CF_TABLE_NOINNERBORDER", m.Barless); err != nil {
		return m, err
	}

	borders, err := m.Table.TableBorders()
	if err != nil {
		return m, err
	}
	for _, border := range borders {
		if border.Border.Name == "" {
			continue
		}
		if err = border.Border.scrollClientEmptyBorder(); err != nil {
			return m, err
		}
	}
	for _, part := range []string{"LTCorner", "RTCorner", "LBCorner", "RBCorner"} {
		var corner Style
		corner, err = m.Table.reference("GFC_Control_Table_StyleId_" + part)
		if err != nil {
			return m, err
		}
		if err = corner.scrollClientSymbol("GFC_Control_Renderer_Control", "GFC_CtrlTheme_Bitmap_Control_Panel_Renderer_Control"); err != nil {
			return m, err
		}
		if err = corner.scrollClientSymbol("GFC_Control_Panel_Child_Border", "GFC_CtrlTheme_Bitmap_Control_Panel_Child_Border"); err != nil {
			return m, err
		}
		size, e := corner.scrollSize("GFC_Control_Panel_Size_Default")
		if e != nil {
			return m, e
		}
		if size != [2]int32{} {
			return m, fmt.Errorf("%s has a nonzero ScrollPanel corner query", corner.Name)
		}
		fillFlag, e := corner.flagName("GFC_Control_Panel_Flag_NoInnerFill")
		if e != nil {
			return m, e
		}
		if fillFlag == "" {
			if err = corner.scrollClientFlag("GFC_Control_Panel_Flag_NoBorder", "GPanelCtrl", "GFC_CF_PANEL_NOBORDER"); err != nil {
				return m, err
			}

			if part == "RBCorner" && !m.Barless {
				m.BottomRight = corner
			}
			continue
		}
		if fillFlag != "GFC_CF_PANEL_NOINNERFILL" {
			return m, fmt.Errorf("%s has unknown corner fill %q", corner.Name, fillFlag)
		}
		geometry, e := corner.PanelTitleGeometry()
		if e != nil {
			return m, e
		}
		if geometry.Border.Name == "" {
			continue
		}
		if geometry.EmptyBorder {
			if err = geometry.Border.scrollClientEmptyBorder(); err != nil {
				return m, err
			}
			continue
		}
		if err = geometry.Border.scrollClientSymbol("GFC_Control_Renderer_Control", "GFC_CtrlTheme_Bitmap_Control_Border_Renderer_ControlStandard"); err != nil {
			return m, err
		}
		if part == "RBCorner" && !m.Barless {
			geometry.Label = Style{}
			m.BottomRight, m.CornerBorder = corner, geometry
		}
	}
	if m.Barless {
		return m, nil
	}
	if m.Hidden[0] || m.Hidden[1] {
		m.BottomRight, m.CornerBorder = Style{}, PanelTitleGeometry{}
	}
	if m.Bars.Scroll[0] <= 0 || m.Bars.Scroll[0] != m.Bars.Scroll[1] {
		return m, fmt.Errorf("%s requires qualified positive square Scroll metrics", s.Name)
	}
	for axis := range 2 {
		if m.Hidden[axis] {
			continue
		}
		if err = m.Bars.ValidatePaintLayers(axis); err != nil {
			return m, err
		}
	}
	return m, nil
}

func (s Style) scrollPanelReceiver() (frame Style, inner []PanelLayer, err error) {
	if s.scrollClientSymbol("GFC_Control_Renderer_Control", "GFC_CtrlTheme_Bitmap_Control_Panel_Renderer_Control") == nil {
		for _, key := range []string{"GFC_Control_Update_ChildLayout", "GFC_Control_ScrollPanel_Child_ScrollFrame", "GFC_Control_ScrollPanel_StyleId_ScrollFrame"} {

			v, found, e := s.registry.find(s.Name, key)
			if e != nil {
				return frame, nil, e
			}
			if found && (v.kind != numberValue || v.name != "0") {
				return frame, nil, fmt.Errorf("%s mixes a Panel renderer with %s", s.Name, key)
			}
		}
		standard, e := s.registry.Lookup("GFC_Control_StandardScrollFrame_Style")
		if e != nil || standard == nil {
			return frame, nil, errors.Join(e, fmt.Errorf("%s has no default ScrollFrame style", s.Name))
		}
		if inner, err = s.PanelInner("Default"); err != nil {
			return frame, nil, err
		}
		for _, state := range []string{"Disable", "Winoff", "WinoffDisable"} {
			other, e := s.PanelInner(state)
			if e != nil {
				return frame, nil, e
			}
			if !slices.Equal(inner, other) {
				return frame, nil, fmt.Errorf("%s paints a ScrollPanel by focus or enable state", s.Name)
			}
		}
		return *standard, inner, nil
	}
	for _, p := range [][2]string{
		{"GFC_Control_Renderer_Control", "GFC_CtrlTheme_Bitmap_Control_ScrollPanel_Renderer_Control"},
		{"GFC_Control_Update_ChildLayout", "GFC_CtrlTheme_Bitmap_Control_ScrollPanel_Update_ChildLayout"},
		{"GFC_Control_ScrollPanel_Child_ScrollFrame", "GFC_CtrlTheme_Bitmap_Control_ScrollPanel_Child_ScrollFrame"},
	} {
		if err = s.scrollClientSymbol(p[0], p[1]); err != nil {
			return frame, nil, err
		}
	}
	if err = s.scrollClientFlag("GFC_Control_ScrollPanel_Flag_NoInnerFill", "GScrollPanelCtrl", "GFC_CF_SCROLLPANEL_NOINNERFILL"); err != nil {
		return frame, nil, err
	}
	frame, err = s.reference("GFC_Control_ScrollPanel_StyleId_ScrollFrame")
	return frame, nil, err
}

func (s Style) scrollClientSymbol(key, want string) error {

	v, found, err := s.registry.find(s.Name, key)
	if err != nil {
		return err
	}
	if !found || v.kind != symbolValue || v.name != want {
		return fmt.Errorf("%s[%s] has an unsupported ScrollPanel provider", s.Name, key)
	}
	return nil
}

func (s Style) scrollClientFlag(key, class, want string) error {
	return s.scrollClientToggle(key, class, want, false)
}

func (s Style) scrollClientToggle(key, class, want string, allowOff bool) error {
	v, err := s.registry.resolve(s.Name, key)
	if err != nil {
		return err
	}
	if allowOff && v.kind == numberValue && v.name == "0" {
		return nil
	}
	flags, err := atoms(v, "GFlags")
	if err != nil || !slices.Equal(flags, []string{class, want}) {
		return fmt.Errorf("%s[%s] is outside the ordinary ScrollPanel profile", s.Name, key)
	}
	return nil
}

func (s Style) scrollClientEmptyBorder() error {
	if err := s.scrollClientSymbol("GFC_Control_Renderer_Control", "GFC_CtrlTheme_Bitmap_Control_Border_Renderer_ControlEmpty"); err != nil {
		return err
	}
	for _, part := range []string{"Margin", "ExtraMargin"} {
		raw, err := s.registry.resolve(s.Name, "GFC_Control_Border_Size_"+part)
		if err != nil {
			return err
		}
		insets, err := margin(raw)
		if err != nil {
			return err
		}
		if insets != [4]int{} {
			return fmt.Errorf("%s has nonzero ScrollPanel %s", s.Name, part)
		}
	}
	return nil
}

func (s Style) scrollChildren(axis int) (hidden, noArrows bool, err error) {
	prefix, first, last := "H", "LeftButton", "RightButton"
	if axis == 1 {
		prefix, first, last = "V", "UpButton", "DownButton"
	}
	var off [3]bool
	for i, part := range []string{first, last, prefix + "Grip"} {
		key := "GFC_Control_Scroll_Child_" + part
		v, _, e := s.registry.find(s.Name, key)
		if e != nil {
			return false, false, e
		}
		if v.kind == numberValue && v.name == "0" {
			off[i] = true
			continue
		}
		want := "GFC_CtrlTheme_Bitmap_Control_Scroll_Child_" + part
		if i == 2 {
			want += "Button"
		}
		if e = s.scrollClientSymbol(key, want); e != nil {
			return false, false, e
		}
	}
	if off[0] != off[1] || off[2] && !off[0] {
		return false, false, fmt.Errorf("%s has incomplete %s scroll controls", s.Name, prefix)
	}
	flag, err := s.registry.resolve(s.Name, "GFC_Control_Scroll_Flag_NoUpDownButtons")
	if err != nil {
		return false, false, err
	}
	suppress := flag.kind != numberValue || flag.name != "0"
	if suppress {
		if err = s.scrollClientFlag("GFC_Control_Scroll_Flag_NoUpDownButtons", "GScrollCtrl", "GFC_CF_SCROLL_NOUPDOWNBUTTONS"); err != nil {
			return false, false, err
		}
	}
	return off[2], off[0] || suppress, nil
}
