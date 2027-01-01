package theme

import (
	"fmt"
	"math"
	"slices"
)

type SliderItemMetrics struct {
	Offset                 [2]int
	Tick, MinorTick        [2]int
	TickMargin, TextMargin [4]int
	Font                   FontFace
}

func (s Style) SliderItemMetrics(vertical bool) (m SliderItemMetrics, err error) {
	if s.registry == nil {
		return m, fmt.Errorf("slider items require the active theme")
	}
	for key, want := range map[string]string{
		"GFC_Control_Slider_Renderer_TickItem": "GFC_CtrlTheme_Bitmap_Control_Slider_Renderer_TickItem",
		"GFC_Control_Slider_Renderer_TextItem": "GFC_CtrlTheme_Bitmap_Control_Slider_Renderer_TextItem",
		"GFC_Control_Slider_Child_TickItem":    "GFC_CtrlTheme_Bitmap_Control_Slider_Child_TickItem",
		"GFC_Control_Slider_Child_TextItem":    "GFC_CtrlTheme_Bitmap_Control_Slider_Child_TextItem",
	} {
		got, ok, e := s.registry.find(s.Name, key)
		if e != nil {
			return m, e
		}
		if !ok || got.kind != symbolValue || got.name != want {
			return m, fmt.Errorf("unsupported slider item provider %s", key)
		}
	}
	axis := "H"
	if vertical {
		axis = "V"
	}
	align, err := s.sliderFlags(axis + "Items_Align")
	if err != nil {
		return m, err
	}
	if !slices.Equal(align, []string{"GFC_CF_SLIDER_ITEMS_TOPLEFT"}) {
		return m, fmt.Errorf("unsupported slider item alignment")
	}
	recalc, err := s.sliderFlags("Items_Recalc")
	if err != nil {
		return m, err
	}

	if len(recalc) != 0 && !slices.Equal(recalc, []string{"GFC_CF_SLIDER_ITEMS_RECALC"}) {
		return m, fmt.Errorf("unsupported slider item recalc flags")
	}
	for _, field := range []struct {
		key, kind string
		out       *[2]int
	}{
		{"ItemsOffset", "GPoint", &m.Offset},
		{"TickItem", "GSize", &m.Tick},
		{"TickItemMinor", "GSize", &m.MinorTick},
	} {
		v, e := s.registry.resolve(s.Name, "GFC_Control_Slider_Size_"+axis+field.key)
		if e != nil {
			return m, e
		}
		args, e := vector(v, field.kind, 2)
		if e != nil {
			return m, e
		}
		for i, arg := range args {
			n, e := integer(arg)
			if e != nil || n < math.MinInt32 || n > math.MaxInt32 || field.kind == "GSize" && n <= 0 {
				return m, fmt.Errorf("invalid slider %s%s", axis, field.key)
			}
			field.out[i] = n
		}
	}
	for _, field := range []struct {
		key string
		out *[4]int
	}{
		{"TickItemMargin", &m.TickMargin},
		{"ItemMargin", &m.TextMargin},
	} {
		v, e := s.registry.resolve(s.Name, "GFC_Control_Slider_Size_"+axis+field.key)
		if e != nil {
			return m, e
		}
		*field.out, e = margin(v)
		if e != nil {
			return m, e
		}
		for _, n := range *field.out {
			if n < 0 || n > math.MaxInt32 {
				return m, fmt.Errorf("invalid slider %s%s", axis, field.key)
			}
		}
	}
	m.Font, err = s.registry.fontFace(s.Name, "GFC_Control_Slider_Font_Text")
	if err == nil && m.Font.Size > math.MaxInt32 {
		err = fmt.Errorf("slider item font exceeds signed coordinates")
	}
	return m, err
}
