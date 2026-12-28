package theme

import (
	"fmt"
	"math"
	"slices"
)

func (s Style) ButtonBorder() (out [4]int32, err error) {
	v, err := s.registry.resolve(s.Name, "GFC_Control_Button_Size_BorderMargin")
	if err != nil {
		return out, err
	}
	b, err := margin(v)
	if err != nil {
		return out, err
	}
	for i, n := range b {
		if n < 0 || n > math.MaxInt32 {
			return out, fmt.Errorf("invalid button border %d", n)
		}
		out[i] = int32(n)
	}
	return out, nil
}

var buttonStates = [32]string{
	"Default", "Press", "Disable", "Rollover", "Focus", "FocusPress", "FocusDisable", "FocusRollover",
	"Toggle", "TogglePress", "ToggleDisable", "ToggleRollover", "ToggleFocus", "ToggleFocusPress", "ToggleFocusDisable", "ToggleFocusRollover",
	"Inactive", "InactivePress", "InactiveDisable", "InactiveRollover", "InactiveToggle", "InactiveTogglePress", "InactiveToggleDisable", "InactiveToggleRollover",
	"Winoff", "WinoffPress", "WinoffDisable", "WinoffRollover", "WinoffToggle", "WinoffTogglePress", "WinoffToggleDisable", "WinoffToggleRollover",
}

func (s Style) ButtonImage(name string, rollover bool) (*PanelLayer, error) {
	initial := slices.Index(buttonStates[:], name)
	if initial < 0 || s.registry == nil {
		return nil, fmt.Errorf("invalid button image state %q", name)
	}
	for state := initial; state < len(buttonStates); state = nextButtonState(state, rollover) {
		raw, ok, err := s.registry.find(s.Name, "GFC_Control_Button_Image_"+buttonStates[state])
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		v, err := s.registry.evaluate(s.Name, raw)
		if err != nil {
			return nil, err
		}
		if v.kind == numberValue && v.name == "0" || v.kind == call && v.name == "GBitmap" && len(v.args) == 0 {
			continue
		}
		return s.buttonImageLayer(v, initial%4)
	}
	return nil, nil
}

func (s Style) buttonPoint(key string) ([2]int, error) {
	var p [2]int
	raw, err := s.registry.resolve(s.Name, "GFC_Control_Button_Size_"+key)
	if err != nil {
		return p, err
	}
	args, err := vector(raw, "GPoint", 2)
	if err != nil {
		return p, err
	}
	for i := range p {
		p[i], err = integer(args[i])
		if err != nil {
			return p, err
		}
	}
	return p, nil
}

func (s Style) ButtonArtModulation(disabled bool) ([4]byte, error) {
	layer, err := s.buttonImagePaint(nil, disabled)
	if err != nil {
		return [4]byte{}, err
	}
	if layer.Overwrite || layer.SignedRGB || layer.Add {
		return [4]byte{}, fmt.Errorf("unsupported explicit button art blend for %s", s.Name)
	}
	return layer.Modulate, nil
}

func (s Style) buttonImagePaint(bitmap *value, disabled bool) (PanelLayer, error) {
	if s.registry == nil {
		return PanelLayer{}, fmt.Errorf("button image has no active theme")
	}
	paint := "Default"
	if disabled {
		paint = "Disable"
	}
	symbol := func(key string) value { return value{kind: symbolValue, name: key} }
	fields := map[string]value{
		"FactorColor":   symbol("GFC_Control_Button_Color_Image_" + paint),
		"FactorCombine": symbol("GFC_Control_Button_Combine_Image_" + paint + "_Factor"),
		"DestCombine":   symbol("GFC_Control_Button_Combine_Image_" + paint + "_Dest"),
	}
	if bitmap != nil {
		fields["Image"] = *bitmap
		return s.registry.panelLayer(s.Name, value{fields: fields})
	}
	return s.registry.bitmapPaint(s.Name, value{fields: fields})
}

func (s Style) buttonImageLayer(bitmap value, effect int) (*PanelLayer, error) {
	layer, err := s.buttonImagePaint(&bitmap, effect == 2)
	if err != nil {
		return nil, err
	}
	offset, err := s.buttonPoint("ContentOffset")
	if err != nil {
		return nil, err
	}
	if effect == 1 {
		flag, err := s.registry.resolve(s.Name, "GFC_Control_Button_Flag_DownOffset")
		if err != nil {
			return nil, err
		}
		if flag.kind != numberValue || flag.name != "0" {
			flags, err := atoms(flag, "GFlags")
			if err != nil {
				return nil, err
			}
			if slices.Contains(flags, "GFC_CF_BUTTON_DOWNOFFSET_CONTENT") {
				down, err := s.buttonPoint("DownOffset_Content")
				if err != nil {
					return nil, err
				}
				offset[0] += down[0]
				offset[1] += down[1]
			}
		}
	}
	layer.Indent = [4]int{offset[0], offset[1], -offset[0], -offset[1]}
	return &layer, nil
}
