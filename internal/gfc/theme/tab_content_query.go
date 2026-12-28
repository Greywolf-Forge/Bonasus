// SPDX-License-Identifier: MIT
package theme

import (
	"fmt"
	"math"
)

func (s Style) TabLeafLayoutDefaults(kind string) (uint32, error) {
	if s.registry == nil {
		return 0, fmt.Errorf("Tab leaf query requires an active theme")
	}
	var renderer, control string
	var defaults uint32
	switch kind {
	case "HSeparator", "VSeparator":

		_, err := s.SeparatorGeometry(kind == "VSeparator")
		if kind == "VSeparator" {
			return 0x220043, err
		}
		return 0x220034, err
	case "DropDown":

		renderer = "GFC_CtrlTheme_Bitmap_Control_ComboBox_Renderer_Control"
		defaults = 0x440034
	case "Edit":

		renderer = "GFC_CtrlTheme_Bitmap_Control_Edit_Renderer_Control"
		chars, lines, err := s.editCounts()
		if err != nil {
			return 0, err
		}
		defaults = 0x20004
		if chars > 0 && chars <= 50 {
			defaults = 0x40001
		}
		if lines > 0 && lines <= 10 {
			defaults |= 0x400010
		} else {
			defaults |= 0x200030
		}
		flag, err := s.registry.resolve(s.Name, "GFC_Control_Edit_Flag_Multiline")
		if err != nil || flag.kind != numberValue || flag.name != "0" {
			return 0, fmt.Errorf("single-line Edit required")
		}
	case "Label":
		renderer = "GFC_CtrlTheme_Bitmap_Control_Label_Renderer_Control"
		control = "Label"
		defaults = 0x440031
	case "CheckBox":
		renderer = "GFC_CtrlTheme_Bitmap_Control_Button_Renderer_ControlToggle"
		control = "Button"
		defaults = 0x440031
	case "HSlider":
		renderer = "GFC_CtrlTheme_Bitmap_Control_Slider_Renderer_Control"
		defaults = 0x420034
	case "VSlider":
		renderer = "GFC_CtrlTheme_Bitmap_Control_Slider_Renderer_Control"
		defaults = 0x240043
	default:
		return 0, fmt.Errorf("unresolved Tab leaf query for %s", kind)
	}
	value, found, err := s.registry.find(s.Name, "GFC_Control_Renderer_Control")
	if err != nil {
		return 0, err
	}
	if !found || value.kind != symbolValue || value.name != renderer {
		return 0, fmt.Errorf("%s has no qualified %s size provider", s.Name, kind)
	}
	if control != "" {
		for _, field := range []string{"Multiline", "Crop"} {
			key := "GFC_Control_" + control + "_Flag_" + field
			value, err := s.registry.resolve(s.Name, key)
			if err != nil {
				return 0, err
			}
			if value.kind != numberValue || value.name != "0" {
				return 0, fmt.Errorf("%s[%s] needs its source text query policy", s.Name, key)
			}
		}
	}
	return defaults, nil
}

func (s Style) TabEditQueries(inkX, lineHeight, maxWidth int32) (preferred, minimum [2]int32, err error) {
	g, err := s.EditGeometry()
	if err != nil {
		return preferred, minimum, err
	}
	chars, _, err := s.editCounts()
	if err != nil {
		return preferred, minimum, err
	}
	preferred, minimum, err = editQueries(g.Inner, g.Default, chars, 1, inkX, lineHeight, maxWidth)
	if err != nil {
		return preferred, minimum, err
	}
	for axis := range 2 {
		margin := int64(g.Border[axis]) + int64(g.Border[axis+2])
		if margin < 0 || margin+int64(max(preferred[axis], minimum[axis])) > math.MaxInt32 {
			return preferred, minimum, fmt.Errorf("Edit border exceeds GFC coordinates")
		}
		preferred[axis] += int32(margin)
		minimum[axis] += int32(margin)
	}
	return preferred, minimum, nil
}
