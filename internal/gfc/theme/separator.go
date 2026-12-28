package theme

import (
	"fmt"
	"math"
)

type SeparatorGeometry struct {
	Margin    [4]int32
	Thickness int32
	vertical  bool
}

func (s Style) StandardSeparator() (Style, error) {
	if s.registry == nil {
		return Style{}, fmt.Errorf("separator requires the active theme")
	}
	style, err := s.registry.Lookup("GFC_Control_StandardSeparator_Style")
	if err != nil {
		return Style{}, err
	}
	if style == nil {
		return Style{}, fmt.Errorf("missing StandardSeparator style")
	}
	return *style, nil
}

func (s Style) HorizontalSeparatorGeometry() (SeparatorGeometry, error) {
	return s.SeparatorGeometry(false)
}

func separatorAxis(vertical bool) string {
	if vertical {
		return "V"
	}
	return "H"
}

func (s Style) SeparatorGeometry(vertical bool) (g SeparatorGeometry, err error) {
	g.vertical = vertical
	axis := separatorAxis(vertical)
	if s.registry == nil {
		return g, fmt.Errorf("separator requires the active theme")
	}
	renderer, ok, err := s.registry.find(s.Name, "GFC_Control_Renderer_Control")
	if err != nil {
		return g, err
	}
	if !ok || renderer.kind != symbolValue || renderer.name != "GFC_CtrlTheme_Bitmap_Control_Separator_Renderer_Control" {
		return g, fmt.Errorf("unsupported separator renderer on %s", s.Name)
	}
	raw, err := s.registry.resolve(s.Name, "GFC_Control_Separator_Size_"+axis+"Margin")
	if err != nil {
		return g, err
	}
	in, err := margin(raw)
	if err != nil {
		return g, err
	}
	for i, n := range in {
		if n < 0 || n > math.MaxInt32 {
			return g, fmt.Errorf("invalid separator margin")
		}
		g.Margin[i] = int32(n)
	}
	raw, err = s.registry.resolve(s.Name, "GFC_Control_Separator_Size_"+axis+"Thickness")
	if err != nil {
		return g, err
	}
	n, err := integer(raw)
	if err != nil || n < 0 || n > math.MaxInt32 {
		return g, fmt.Errorf("invalid separator thickness")
	}
	g.Thickness = int32(n)
	width, height := int64(g.Margin[0])+int64(g.Margin[2]), int64(g.Margin[1])+int64(g.Margin[3])
	if vertical {
		width += int64(g.Thickness)
	} else {
		height += int64(g.Thickness)
	}
	if width > math.MaxInt32 || height > math.MaxInt32 {
		return g, fmt.Errorf("separator minimum exceeds coordinates")
	}
	return g, nil
}

func (g SeparatorGeometry) Minimum() [2]int32 {
	size := [2]int32{g.Margin[0] + g.Margin[2], g.Margin[1] + g.Margin[3]}
	if g.vertical {
		size[0] += g.Thickness
	} else {
		size[1] += g.Thickness
	}
	return size
}

func (g SeparatorGeometry) BarRect(width, height int32) [4]int32 {
	m := g.Margin
	innerWidth, innerHeight := int64(width)-int64(m[0])-int64(m[2]), int64(height)-int64(m[1])-int64(m[3])
	if innerWidth <= 0 || innerHeight <= 0 {
		return [4]int32{}
	}
	half := g.Thickness >> 1
	if g.vertical {
		return [4]int32{m[0] + int32(innerWidth/2) - half + 1, m[1], 2 * half, int32(innerHeight)}
	}
	return [4]int32{m[0], m[1] + int32(innerHeight/2) - half + 1, int32(innerWidth), 2 * half}
}

func (s Style) HorizontalSeparatorLayers(disabled bool) ([]PanelLayer, error) {
	return s.SeparatorLayers(false, disabled)
}

func (s Style) SeparatorLayers(vertical, disabled bool) ([]PanelLayer, error) {
	state := "Default"
	if disabled {
		state = "Disable"
	}
	return s.BitmapLayers("GFC_CtrlTheme_Bitmap_Control_Separator_Skin_" + separatorAxis(vertical) + "Bar_" + state)
}
