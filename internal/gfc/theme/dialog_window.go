package theme

import (
	"fmt"
	"slices"
)

func (s Style) DialogWindowPaint() (TitledWindowPaint, error) {
	fail := func(why string) (TitledWindowPaint, error) {
		return TitledWindowPaint{}, fmt.Errorf("dialog window %s: %s", s.Name, why)
	}
	if s.registry == nil {
		return fail("no active theme")
	}
	renderer, found, err := s.registry.find(s.Name, "GFC_Control_Renderer_Control")
	if err != nil {
		return TitledWindowPaint{}, err
	}
	if !found || renderer.name != "GFC_CtrlTheme_Bitmap_Control_Window_Renderer_Control" {
		return fail("unqualified Window renderer")
	}

	for _, name := range []string{"NoTitleBar", "NoBorder", "NoInnerBorder", "NoInnerFill"} {
		v, err := s.registry.resolve(s.Name, "GFC_Control_Window_Flag_"+name)
		if err != nil {
			return TitledWindowPaint{}, err
		}
		if v.kind == numberValue && v.name == "0" {
			continue
		}
		flags, err := atoms(v, "GFlags")
		if err == nil && len(flags) == 1 && flags[0] == "GWindowCtrl" {
			continue
		}
		return fail("unsupported " + name + " flag")
	}

	for _, part := range []string{"OuterBorder", "InnerBorder"} {
		border, err := s.reference("GFC_CtrlTheme_Bitmap_Control_Window_StyleId_" + part + "_Normal")
		if err != nil {
			return TitledWindowPaint{}, err
		}
		r, ok, err := s.registry.find(border.Name, "GFC_Control_Renderer_Control")
		if err != nil {
			return TitledWindowPaint{}, err
		}
		if !ok || r.name != "GFC_CtrlTheme_Bitmap_Control_Border_Renderer_ControlEmpty" {
			return fail("nonempty " + part)
		}
		for _, name := range []string{"Margin", "ExtraMargin"} {
			raw, err := s.registry.resolve(border.Name, "GFC_Control_Border_Size_"+name)
			if err != nil {
				return TitledWindowPaint{}, err
			}
			m, err := margin(raw)
			if err != nil {
				return TitledWindowPaint{}, err
			}
			if m != [4]int{} {
				return fail("nonzero " + part + " " + name)
			}
		}
	}

	bar, err := s.reference("GFC_CtrlTheme_Bitmap_Control_Window_StyleId_TitleBar_Normal")
	if err != nil {
		return TitledWindowPaint{}, err
	}
	for property, want := range map[string]string{
		"GFC_Control_Update_ChildLayout":  "GFC_CtrlTheme_Bitmap_Control_TitleBar_Update_ChildLayout",
		"GFC_Control_TitleBar_Child_Text": "GFC_CtrlTheme_Bitmap_Control_TitleBar_Child_Label",
	} {
		got, ok, err := bar.registry.find(bar.Name, property)
		if err != nil {
			return TitledWindowPaint{}, err
		}
		if !ok || got.name != want {
			return fail("unsupported TitleBar " + property)
		}
	}
	const bitmap = "GFC_CtrlTheme_Bitmap_Control_TitleBar_"
	raw, err := bar.registry.resolve(bar.Name, bitmap+"Flag_Label_Align")
	if err != nil {
		return TitledWindowPaint{}, err
	}
	align, err := atoms(raw, "GFlags")
	if err != nil || len(align) != 3 || align[0] != "GBitmapThemeAlign" ||
		!slices.Contains(align, "GFC_BITMAPTHEME_ALIGN_LEFT") || !slices.Contains(align, "GFC_BITMAPTHEME_STRETCHY") {
		return fail("unsupported TitleBar Label alignment")
	}
	zero := func(property string) bool {
		raw, e := bar.registry.resolve(bar.Name, property)
		if e != nil {
			return false
		}
		v, e := integer(raw)
		return e == nil && v == 0
	}
	if !zero(bitmap + "Size_Label_Width") {
		return fail("explicit TitleBar Label width")
	}
	for _, state := range []string{"Default", "Winoff"} {
		for _, group := range []string{"Left", "Center", "Right"} {
			key := bitmap + "Size_" + group + "Item_"
			if !zero(key + "Width_" + state) {
				return fail("explicit TitleBar group width")
			}
			raw, e := bar.registry.resolve(bar.Name, key+"Margin_"+state)
			if e != nil {
				return TitledWindowPaint{}, e
			}
			m, e := margin(raw)
			if e != nil || m != [4]int{} {
				return fail("nonzero TitleBar group margin")
			}
		}
	}
	out, err := s.TitledWindowPaint(false)
	if err != nil {
		return out, err
	}
	labelAlign, err := out.Label.LabelAlignment()
	if err != nil {
		return TitledWindowPaint{}, err
	}
	if labelAlign[0] != 0 {
		return fail("unsupported title Label horizontal alignment")
	}
	return out, nil
}
