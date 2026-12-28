package theme

import "fmt"

type WindowSurface struct {
	Layers  []PanelLayer
	Content [4]int
	Border  [4]int
}

func (s Style) NormalWindowSurface() (*WindowSurface, error) {
	if s.registry == nil {
		return nil, nil
	}
	renderer, ok, err := s.registry.find(s.Name, "GFC_Control_Renderer_Control")
	if err != nil || !ok || renderer.name != "GFC_CtrlTheme_Bitmap_Control_Window_Renderer_Control" {
		return nil, err
	}
	windowFlag := func(name, bit string) (bool, error) {
		v, err := s.registry.resolve(s.Name, "GFC_Control_Window_Flag_"+name)
		if err != nil {
			return false, err
		}
		if v.kind == numberValue && v.name == "0" {
			return false, nil
		}
		bits, err := atoms(v, "GFlags")
		if err != nil || len(bits) != 2 || bits[0] != "GWindowCtrl" || bits[1] != bit {
			return false, fmt.Errorf("%s has invalid window flag %s", s.Name, name)
		}
		return true, nil
	}
	noTitle, err := windowFlag("NoTitleBar", "GFC_CF_WINDOW_NOTITLEBAR")
	if err != nil || !noTitle {
		return nil, err
	}
	noGrip, err := windowFlag("NoResizeGrip", "GFC_CF_WINDOW_NORESIZEGRIP")
	if err != nil || !noGrip {
		return nil, err
	}
	noBorder, err := windowFlag("NoBorder", "GFC_CF_WINDOW_NOBORDER")
	if err != nil || noBorder {
		return nil, err
	}
	noInnerBorder, err := windowFlag("NoInnerBorder", "GFC_CF_WINDOW_NOINNERBORDER")
	if err != nil || noInnerBorder {
		return nil, err
	}
	out := new(WindowSurface)
	out.Content, err = s.FormMargin()
	if err != nil {
		return nil, err
	}
	var inset [4]int
	var borders [3][]PanelLayer
	for i, part := range []string{"OuterBorder", "InFrameBorder", "InnerBorder"} {
		border, e := s.reference("GFC_CtrlTheme_Bitmap_Control_Window_StyleId_" + part + "_Normal")
		if e != nil {
			return nil, e
		}
		render, ok, e := s.registry.find(border.Name, "GFC_Control_Renderer_Control")
		if e != nil {
			return nil, e
		}
		if !ok {
			return nil, fmt.Errorf("%s has no border renderer", border.Name)
		}
		switch render.name {
		case "GFC_CtrlTheme_Bitmap_Control_Border_Renderer_ControlEmpty":
		case "GFC_CtrlTheme_Bitmap_Control_Border_Renderer_ControlStandard":
			borders[i], e = border.BitmapLayers("GFC_CtrlTheme_Bitmap_Control_Border_Skin_Full_Default")
			if e != nil {
				return nil, e
			}
			for j := range borders[i] {
				for side, v := range inset {
					borders[i][j].Indent[side] += v
				}
			}
		default:
			return nil, nil
		}
		for _, property := range []string{"Margin", "ExtraMargin"} {
			v, e := s.registry.resolve(border.Name, "GFC_Control_Border_Size_"+property)
			if e != nil {
				return nil, e
			}
			m, e := margin(v)
			if e != nil {
				return nil, e
			}
			if property == "ExtraMargin" && m != [4]int{} {
				return nil, nil
			}
			for side, pad := range m {
				inset[side] += pad
				out.Content[side] += pad
			}
		}
	}
	out.Border = inset
	noInner, err := windowFlag("NoInnerFill", "GFC_CF_WINDOW_NOINNERFILL")
	if err != nil {
		return nil, err
	}
	if !noInner {
		out.Layers, err = s.BitmapLayers("GFC_CtrlTheme_Bitmap_Control_Window_Skin_Inner_Default")
		if err != nil {
			return nil, err
		}
		for i := range out.Layers {
			for side, v := range inset {
				out.Layers[i].Indent[side] += v
			}
		}
	}
	for i := len(borders) - 1; i >= 0; i-- {
		out.Layers = append(out.Layers, borders[i]...)
	}
	return out, nil
}
