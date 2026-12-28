// SPDX-License-Identifier: MIT
package theme

import (
	"fmt"
	"slices"
)

type ScrollPanelMetrics struct {
	Frame, Table Style
	Insets       [4]int32
	Bars         TableScrollMetrics
}

func (s Style) ScrollPanelMetrics() (m ScrollPanelMetrics, err error) {
	if s.registry == nil {
		return m, fmt.Errorf("ScrollPanel client requires the mounted theme")
	}
	for _, p := range [][2]string{
		{"GFC_Control_Renderer_Control", "GFC_CtrlTheme_Bitmap_Control_ScrollPanel_Renderer_Control"},
		{"GFC_Control_Update_ChildLayout", "GFC_CtrlTheme_Bitmap_Control_ScrollPanel_Update_ChildLayout"},
		{"GFC_Control_ScrollPanel_Child_ScrollFrame", "GFC_CtrlTheme_Bitmap_Control_ScrollPanel_Child_ScrollFrame"},
	} {
		if err = s.scrollClientSymbol(p[0], p[1]); err != nil {
			return m, err
		}
	}
	if err = s.scrollClientFlag("GFC_Control_ScrollPanel_Flag_NoInnerFill", "GScrollPanelCtrl", "GFC_CF_SCROLLPANEL_NOINNERFILL"); err != nil {
		return m, err
	}
	m.Frame, err = s.reference("GFC_Control_ScrollPanel_StyleId_ScrollFrame")
	if err != nil {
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
	for _, part := range []string{"HScroll", "VScroll"} {
		var bar Style
		bar, err = m.Table.reference("GFC_Control_Table_StyleId_" + part)
		if err != nil {
			return m, err
		}
		for _, provider := range [][2]string{
			{"GFC_Control_Renderer_Control", "GFC_CtrlTheme_Bitmap_Control_Scroll_Renderer_Control"},
			{"GFC_Control_Update_ChildLayout", "GFC_CtrlTheme_Bitmap_Control_Scroll_Update_ChildLayout"},
		} {
			if err = bar.scrollClientSymbol(provider[0], provider[1]); err != nil {
				return m, err
			}
		}
	}
	if err = m.Table.scrollClientFlag("GFC_Control_Table_Flag_NoInnerBorder", "GTableCtrl", "GFC_CF_TABLE_NOINNERBORDER"); err != nil {
		return m, err
	}

	for _, part := range []string{"OuterBorder", "InnerBorder"} {
		var border Style
		border, err = m.Table.reference("GFC_Control_Table_StyleId_" + part)
		if err != nil {
			return m, err
		}
		if err = border.scrollClientEmptyBorder(); err != nil {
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
		if err = corner.scrollClientFlag("GFC_Control_Panel_Flag_NoInnerFill", "GPanelCtrl", "GFC_CF_PANEL_NOINNERFILL"); err != nil {
			return m, err
		}
		var border Style
		border, err = corner.reference("GFC_Control_Panel_StyleId_Border")
		if err != nil {
			return m, err
		}
		if err = border.scrollClientEmptyBorder(); err != nil {
			return m, err
		}
	}
	m.Bars, err = m.Table.TableScrollMetrics()
	if err != nil {
		return m, err
	}
	if m.Bars.Scroll[0] <= 0 || m.Bars.Scroll[0] != m.Bars.Scroll[1] {
		return m, fmt.Errorf("%s requires qualified positive square Scroll metrics", s.Name)
	}
	for axis := range 2 {
		if err = m.Bars.ValidatePaintLayers(axis); err != nil {
			return m, err
		}
	}
	return m, nil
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
	v, err := s.registry.resolve(s.Name, key)
	if err != nil {
		return err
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
