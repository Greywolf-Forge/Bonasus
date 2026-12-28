package theme

import "fmt"

func (s Style) StandardButtonPaint() (bool, error) {

	if s.registry == nil {
		return false, nil
	}
	v, ok, err := s.registry.find(s.Name, "GFC_Control_Renderer_Control")
	return ok && v.kind == symbolValue && v.name == "GFC_CtrlTheme_Bitmap_Control_Button_Renderer_ControlStandard", err
}

func (s Style) LabelButtonPaint() (bool, error) {
	if s.registry == nil {
		return false, nil
	}
	v, ok, err := s.registry.find(s.Name, "GFC_Control_Renderer_Control")
	return ok && v.kind == symbolValue && v.name == "GFC_CtrlTheme_Bitmap_Control_Button_Renderer_ControlLabel", err
}

func (s Style) ToggleButtonPaint() (bool, error) {
	if s.registry == nil {
		return false, nil
	}
	v, ok, err := s.registry.find(s.Name, "GFC_Control_Renderer_Control")
	return ok && v.kind == symbolValue && v.name == "GFC_CtrlTheme_Bitmap_Control_Button_Renderer_ControlToggle", err
}

type ButtonCaptionColors struct{ Text, Shadow [4]uint8 }

type captionColor struct {
	color [4]uint8
	ok    bool
}
type ButtonCaptionPalette struct{ text, shadow [32]captionColor }

func (s Style) ButtonCaptionPalette() (ButtonCaptionPalette, error) {
	var p ButtonCaptionPalette
	if s.registry == nil {
		return p, fmt.Errorf("caption style has no registry")
	}
	for group, prefix := range [...]string{"", "Focus", "Toggle", "ToggleFocus", "Inactive", "InactiveToggle", "Winoff", "WinoffToggle"} {
		for effect, suffix := range [...]string{"", "Press", "Disable", "Rollover"} {
			state := prefix + suffix
			if state == "" {
				state = "Default"
			}
			idx := group*4 + effect
			for _, field := range []struct {
				prefix      string
				destination *captionColor
			}{
				{"GFC_Control_Button_Color_Text_", &p.text[idx]},
				{"GFC_Control_Button_Color_TextShadow_", &p.shadow[idx]},
			} {
				key := field.prefix + state
				_, ok, e := s.registry.find(s.Name, key)
				if e != nil {
					return p, e
				}
				if !ok {
					continue
				}
				v, e := s.Color(key)
				if e != nil {
					return p, e
				}
				*field.destination = captionColor{color: v, ok: true}
			}
		}
	}
	return p, nil
}

func (p *ButtonCaptionPalette) Resolve(state int, rollover bool) (ButtonCaptionColors, error) {
	if state < 0 || state >= len(p.text) {
		return ButtonCaptionColors{}, fmt.Errorf("invalid button caption state %d", state)
	}
	normal := 0
	if state%4 == 2 {
		normal = 2
	}
	foreground, shadow := p.text[normal], p.shadow[normal]
	for state != len(p.text) {
		if p.text[state].ok {
			foreground = p.text[state]
			if p.shadow[state].ok {
				shadow = p.shadow[state]
			}
			break
		}
		state = nextButtonState(state, rollover)
	}
	if !foreground.ok || !shadow.ok {
		return ButtonCaptionColors{}, fmt.Errorf("unresolved button caption colors")
	}
	return ButtonCaptionColors{Text: foreground.color, Shadow: shadow.color}, nil
}

var buttonFallback = [32]int{32, 0, 0, 0, 0, 1, 2, 4, 0, 8, 8, 8, 8, 9, 10, 12, 0, 1, 2, 3, 8, 9, 10, 11, 16, 17, 18, 19, 20, 21, 22, 23}

func nextButtonState(state int, rollover bool) int {
	if rollover && (state == 4 || state == 12) {
		return state - 1
	}
	return buttonFallback[state]
}

type ButtonCaptionPasses struct {
	TextSourceAlpha, ShadowSourceAlpha, ShadowDraw bool
}

func (s Style) ButtonCaptionPasses(disabled bool) (p ButtonCaptionPasses, err error) {
	if s.registry == nil {
		return p, fmt.Errorf("button caption has no active theme")
	}

	renderer, ok, err := s.registry.find(s.Name, "GFC_Control_Button_Renderer_Text")
	if err != nil {
		return p, err
	}
	if !ok || renderer.kind != symbolValue || renderer.name != "GFC_CtrlTheme_Bitmap_Control_Button_Renderer_Text" {
		return p, fmt.Errorf("%s caption requires the qualified ordinary Text renderer", s.Name)
	}
	state := "Default"
	if disabled {
		state = "Disable"
	}
	combine := func(part string) ([]string, error) {
		v, err := s.registry.resolve(s.Name, "GFC_Control_Button_Combine_"+part+"_"+state+"_Dest")
		if err != nil {
			return nil, err
		}
		if v.kind == numberValue && v.name == "0" {
			return []string{"Disable", "Disable"}, nil
		}
		return atoms(v, "GColorCombine")
	}
	for _, part := range []string{"Text", "TextShadow"} {
		dest, e := combine(part)
		if e != nil || len(dest) != 2 {
			return p, fmt.Errorf("invalid button %s/%s destination: %v", state, part, e)
		}
		if part == "TextShadow" && dest[0] == "Disable" && dest[1] == "Disable" {
			continue
		}
		if dest[0] != "BlendSource" || dest[1] != "Disable" {
			return p, fmt.Errorf("unqualified button %s/%s destination %v", state, part, dest)
		}
		sourceAlpha, e := s.captionFactor("Button", part, state)
		if e != nil {
			return p, e
		}
		if part == "Text" {
			p.TextSourceAlpha = sourceAlpha
		} else {
			p.ShadowSourceAlpha, p.ShadowDraw = sourceAlpha, true
		}
	}
	return p, nil
}

func (s Style) captionFactor(control, part, state string) (bool, error) {
	v, err := s.registry.resolve(s.Name, "GFC_Control_"+control+"_Combine_"+part+"_"+state+"_Factor")
	if err != nil {
		return false, err
	}
	a, err := atoms(v, "GColorCombine")
	if err != nil || len(a) != 2 || a[0] != "Factor" || (a[1] != "Source" && a[1] != "Modulate") {
		return false, fmt.Errorf("unqualified %s %s/%s factor", control, state, part)
	}
	return a[1] == "Source", nil
}

func (s Style) LabelSourceAlpha(state string) (bool, error) {
	return s.captionFactor("Label", "Text", state)
}
