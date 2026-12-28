// SPDX-License-Identifier: MIT
package theme

import (
	"fmt"
	"math"
)

func (s Style) TableOuterBorder() ([]PanelLayer, error) {
	if s.registry == nil {
		return nil, fmt.Errorf("table has no active theme")
	}
	flag, err := s.registry.resolve(s.Name, "GFC_Control_Table_Flag_NoBorder")
	if err != nil {
		return nil, err
	}
	if flag.kind != numberValue || flag.name != "0" {
		bits, err := atoms(flag, "GFlags")
		if err != nil || len(bits) != 2 || bits[1] != "GFC_CF_TABLE_NOBORDER" {
			return nil, fmt.Errorf("invalid table NoBorder flag on %s", s.Name)
		}
		return nil, nil
	}
	border, err := s.reference("GFC_Control_Table_StyleId_OuterBorder")
	if err != nil {
		return nil, err
	}
	return border.BitmapLayers("GFC_CtrlTheme_Bitmap_Control_Border_Skin_Full_Default")
}

func (s Style) FileTableFace() (FontFace, error) {
	if s.registry == nil {
		return FontFace{}, fmt.Errorf("file table has no active theme")
	}
	return s.registry.fontFace(s.Name, "GFC_Control_Font_Normal")
}

func (s Style) FileTableScrollWidth() (int32, error) {
	if s.registry == nil {
		return 0, fmt.Errorf("file table has no active theme")
	}
	v, e := s.registry.resolve(s.Name, "GFC_Control_Table_Size_Scroll")
	if e != nil {
		return 0, e
	}
	xy, e := vector(v, "GSize", 2)
	if e != nil {
		return 0, e
	}
	n, e := integer(xy[0])
	if e != nil || n < 0 || n > math.MaxInt32 {
		return 0, fmt.Errorf("invalid vertical file Table scrollbar extent")
	}
	return int32(n), nil
}
