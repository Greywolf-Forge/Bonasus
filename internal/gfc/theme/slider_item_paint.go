package theme

import (
	"fmt"
	"slices"
)

var sliderTickStates = []string{"Default", "Toggle", "Rollover", "Disable", "Winoff", "WinoffToggle", "WinoffRollover", "WinoffDisable"}

type SliderItemPaint struct {
	Metrics SliderItemMetrics
	Style   Style
	ticks   map[string][]PanelLayer
	text    map[string]ButtonCaptionColors
	passes  [2]ButtonCaptionPasses
}

func (p SliderItemPaint) TickStates() []string                 { return slices.Clone(sliderTickStates) }
func (p SliderItemPaint) TickLayers(state string) []PanelLayer { return p.ticks[state] }

func (p SliderItemPaint) TickState(disabled, rollover, selected, windowOff bool) string {
	state := ""
	if windowOff {
		state = "Winoff"
	}
	switch {
	case disabled:
		state += "Disable"
	case rollover:
		state += "Rollover"
	case selected:
		state += "Toggle"
	}
	if state == "" {
		state = "Default"
	}
	return state
}

func (p SliderItemPaint) TextColors(disabled, windowOff bool) ButtonCaptionColors {
	state := ""
	if windowOff {
		state = "Winoff"
	}
	if disabled {
		state += "Disable"
	}
	if state == "" {
		state = "Default"
	}
	return p.text[state]
}

func (p SliderItemPaint) TextPasses(disabled bool) ButtonCaptionPasses {
	if disabled {
		return p.passes[1]
	}
	return p.passes[0]
}

func (s Style) SliderItemPaint(vertical bool) (p SliderItemPaint, err error) {
	p.Style = s
	p.Metrics, err = s.SliderItemMetrics(vertical)
	if err != nil {
		return p, err
	}
	axis := "H"
	if vertical {
		axis = "V"
	}
	p.ticks = make(map[string][]PanelLayer)
	for _, state := range sliderTickStates {
		key := "GFC_CtrlTheme_Bitmap_Control_Slider_Skin_" + axis + "TickItem_" + state
		v, ok, e := s.registry.find(s.Name, key)
		if e != nil {
			return p, e
		}
		if ok {
			v, e = s.registry.resolve(s.Name, key)
			if e != nil {
				return p, e
			}
		}
		if !ok || v.kind == numberValue && v.name == "0" {
			return p, fmt.Errorf("slider tick %s requires the primitive-color renderer", state)
		}
		p.ticks[state], err = s.BitmapLayers(key)
		if err != nil {
			return p, err
		}
	}
	p.text = make(map[string]ButtonCaptionColors)
	for _, state := range []string{"Default", "Disable", "Winoff", "WinoffDisable"} {
		var colors ButtonCaptionColors
		colors.Text, err = s.sliderItemColor("Text", state)
		if err != nil {
			return p, err
		}
		colors.Shadow, err = s.sliderItemColor("TextShadow", state)
		if err != nil {
			return p, err
		}
		p.text[state] = colors
	}
	for i := range p.passes {
		p.passes[i], err = s.sliderTextPasses(i != 0)
		if err != nil {
			return p, err
		}
	}
	return p, nil
}

func (s Style) sliderTextPasses(disabled bool) (p ButtonCaptionPasses, err error) {
	state := "Default"
	if disabled {
		state = "Disable"
	}
	read := func(part, kind string) (args []string, zero bool, err error) {
		v, err := s.registry.resolve(s.Name, "GFC_Control_Slider_Combine_"+part+"_"+state+"_"+kind)
		if err != nil {
			return nil, false, err
		}
		if v.kind == numberValue && v.name == "0" {
			return nil, true, nil
		}
		args, err = atoms(v, "GColorCombine")
		return args, false, err
	}
	for _, part := range []string{"Text", "TextShadow"} {
		dest, destZero, e := read(part, "Dest")
		if e != nil {
			return p, e
		}
		factor, factorZero, e := read(part, "Factor")
		if e != nil {
			return p, e
		}
		if part == "TextShadow" && destZero && factorZero {
			continue
		}
		if destZero || factorZero || !slices.Equal(dest, []string{"BlendSource", "Disable"}) ||
			len(factor) != 2 || factor[0] != "Factor" || factor[1] != "Source" && factor[1] != "Modulate" {
			return p, fmt.Errorf("unsupported slider %s/%s caption combines", state, part)
		}
		if part == "Text" {
			p.TextSourceAlpha = factor[1] == "Source"
		} else {
			p.ShadowSourceAlpha, p.ShadowDraw = factor[1] == "Source", true
		}
	}
	return p, nil
}

func (s Style) sliderItemColor(part, state string) ([4]uint8, error) {
	key := "GFC_Control_Slider_Color_" + part + "_" + state
	v, ok, err := s.registry.find(s.Name, key)
	if err != nil {
		return [4]uint8{}, err
	}
	if ok {
		v, err = s.registry.resolve(s.Name, key)
		if err != nil {
			return [4]uint8{}, err
		}
	}
	if !ok || v.kind == numberValue && v.name == "0" {
		key = "GFC_Control_Slider_Color_" + part + "_Default"
	}
	return s.Color(key)
}
