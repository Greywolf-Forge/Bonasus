// SPDX-License-Identifier: MIT
package theme

import (
	"fmt"
	"slices"
)

type ButtonBackgrounds struct {
	layers  [32][]PanelLayer
	present [32]bool
}

func (s Style) ButtonBackgrounds() (ButtonBackgrounds, error) {
	var out ButtonBackgrounds
	if s.registry == nil {
		return out, fmt.Errorf("button style %q has no active theme", s.Name)
	}
	for i, name := range buttonStates {
		key := "GFC_CtrlTheme_Bitmap_Control_Button_Skin_" + name
		raw, ok, err := s.registry.find(s.Name, key)
		if err != nil {
			return out, err
		}
		if !ok {
			continue
		}
		v, err := s.registry.evaluate(s.Name, raw)
		if err != nil {
			return out, err
		}
		if v.kind == numberValue && v.name == "0" {
			continue
		}
		if v.kind != skin {
			return out, fmt.Errorf("%s[%s] is not a bitmap skin", s.Name, key)
		}
		out.layers[i], err = s.BitmapLayers(key)
		if err != nil {
			return out, err
		}
		out.present[i] = true
	}
	return out, nil
}

func (p *ButtonBackgrounds) Resolve(name string, rollover bool) ([]PanelLayer, error) {
	i := slices.Index(buttonStates[:], name)
	if i < 0 {
		return nil, fmt.Errorf("invalid button background state %q", name)
	}
	for ; i < len(buttonStates); i = nextButtonState(i, rollover) {
		if p.present[i] {
			return p.layers[i], nil
		}
	}
	return nil, nil
}
