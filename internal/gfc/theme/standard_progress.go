// SPDX-License-Identifier: MIT
package theme

import (
	"fmt"
	"slices"
)

type HorizontalProgress struct {
	Margin                     [4]int
	Preferred                  [2]int32
	Track, Inner, Fill, Border []PanelLayer
}

func (s Style) HorizontalProgress(active, disabled bool) (p HorizontalProgress, err error) {
	if s.registry == nil {
		return p, fmt.Errorf("Progress requires a mounted style")
	}
	r, ok, err := s.registry.find(s.Name, "GFC_Control_Renderer_Control")
	if err != nil {
		return p, err
	}
	if !ok || r.kind != symbolValue || r.name != "GFC_CtrlTheme_Bitmap_Control_Progress_Renderer_Control" {
		return p, fmt.Errorf("unsupported Progress renderer on %s", s.Name)
	}
	size, err := s.registry.resolve(s.Name, "GFC_Control_Progress_Size_HMargin")
	if err != nil {
		return p, err
	}
	if p.Margin, err = margin(size); err != nil {
		return p, err
	}
	if p.Preferred, err = s.scrollSize("GFC_Control_Progress_Size_HDefault"); err != nil {
		return p, err
	}
	flag, err := s.registry.resolve(s.Name, "GFC_Control_Progress_Flag_NoInnerFill")
	if err != nil {
		return p, err
	}
	noInner := false
	if flag.kind != numberValue || flag.name != "0" {
		bits, e := atoms(flag, "GFlags")
		noInner = slices.Equal(bits, []string{"GProgressCtrl", "GFC_CF_PROGRESS_NOINNERFILL"})
		if e != nil || (!noInner && !slices.Equal(bits, []string{"GProgressCtrl", "GFC_CF_PROGRESS_NOINNERFILL_OFF"})) {
			return p, fmt.Errorf("invalid Progress NoInnerFill flags")
		}
	}
	state := ""
	if !active {
		state = "Winoff"
	}
	if disabled {
		state += "Disable"
	}
	states := []string{"Default"}
	if state != "" {
		states = []string{state, "Default"}
	}
	for _, part := range []struct {
		name, color string
		layers      *[]PanelLayer
	}{
		{"HTrack", "", &p.Track}, {"HInner", "Inner", &p.Inner}, {"HFillLeft", "Fill", &p.Fill}, {"HBorder", "", &p.Border},
	} {
		if part.name == "HInner" && noInner {
			continue
		}
		present := false
		for _, state := range states {
			key := "GFC_CtrlTheme_Bitmap_Control_Progress_Skin_" + part.name + "_" + state
			_, ok, e := s.registry.find(s.Name, key)
			if e != nil {
				return p, e
			}
			if !ok {
				continue
			}
			v, e := s.registry.resolve(s.Name, key)
			if e != nil {
				return p, e
			}
			if v.kind == numberValue && v.name == "0" {
				continue
			}
			*part.layers, e = s.BitmapLayers(key)
			if e != nil {
				return p, e
			}
			present = true
			break
		}
		if present || part.color == "" {
			continue
		}
		color, e := s.Color("GFC_Control_Progress_Color_" + part.color + "_Default")
		if e != nil {
			return p, e
		}
		combine, e := s.registry.resolve(s.Name, "GFC_Control_Progress_Combine_"+part.color+"_Default")
		if e != nil {
			return p, e
		}
		ops, e := atoms(combine, "GColorCombine")
		if e != nil || len(ops) != 2 || ops[0] != "BlendSource" {
			return p, fmt.Errorf("unsupported Progress %s primitive combine %v", part.color, ops)
		}
		*part.layers = []PanelLayer{{Center: BitmapFill, Modulate: color}}
	}
	return p, nil
}
