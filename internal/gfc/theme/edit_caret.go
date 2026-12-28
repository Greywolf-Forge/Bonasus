package theme

import (
	"fmt"
	"math"
)

type EditCaretSkin struct {
	Present bool
	Layers  []PanelLayer
}

type EditInsertCaret struct {
	Size, Offset      [2]int32
	Extent            [4]int32
	BlinkMilliseconds int32
	Skins             map[string]EditCaretSkin
}

func (s Style) EditInsertCaret() (p EditInsertCaret, err error) {
	if s.registry == nil {
		return p, fmt.Errorf("insert caret requires an active theme")
	}
	const renderer = "GFC_Control_Edit_Renderer_Caret"
	v, found, err := s.registry.find(s.Name, renderer)
	if err != nil {
		return p, err
	}
	if !found || v.kind != symbolValue || v.name != "GFC_CtrlTheme_Bitmap_Control_Edit_Renderer_Caret" {
		return p, fmt.Errorf("%s[%s] has an unsupported caret renderer", s.Name, renderer)
	}
	for _, field := range []struct {
		key, constructor string
		dst              []int32
	}{
		{"Caret_Insert", "GSize", p.Size[:]},
		{"CaretOffset_Insert", "GPoint", p.Offset[:]},
		{"CaretExtent_Insert", "GRectMargin", p.Extent[:]},
	} {
		key := "GFC_Control_Edit_Size_" + field.key
		_, present, e := s.registry.find(s.Name, key)
		if e != nil {
			return p, e
		}
		if !present {
			continue
		}
		raw, e := s.registry.resolve(s.Name, key)
		if e != nil {
			return p, e
		}
		components, e := vector(raw, field.constructor, len(field.dst))
		if e != nil {
			return p, e
		}
		for i, component := range components {
			n, e := integer(component)
			if e != nil || n < math.MinInt32 || n > math.MaxInt32 {
				return p, fmt.Errorf("%s[%s] has an invalid signed caret component", s.Name, key)
			}
			field.dst[i] = int32(n)
		}
	}
	p.BlinkMilliseconds = 500
	const delay = "GFC_Control_Edit_Delay_BlinkRate"
	_, present, err := s.registry.find(s.Name, delay)
	if err != nil {
		return p, err
	}
	if present {
		raw, e := s.registry.resolve(s.Name, delay)
		if e != nil {
			return p, e
		}
		n, e := integer(raw)
		if e != nil || n < math.MinInt32 || n > math.MaxInt32 {
			return p, fmt.Errorf("%s[%s] is not a signed caret delay", s.Name, delay)
		}
		p.BlinkMilliseconds = int32(n)
	}
	p.Skins = make(map[string]EditCaretSkin, 3)
	for _, state := range []string{"Default", "Inactive", "Disable"} {
		key := "GFC_CtrlTheme_Bitmap_Control_Edit_Skin_Caret_Insert_" + state
		_, present, e := s.registry.find(s.Name, key)
		if e != nil {
			return p, e
		}
		skin := EditCaretSkin{}
		if present {
			raw, e := s.registry.resolve(s.Name, key)
			if e != nil {
				return p, e
			}
			if raw.kind != numberValue || raw.name != "0" {
				skin.Present = true
				skin.Layers, e = s.BitmapLayers(key)
				if e != nil {
					return p, e
				}
			}
		}
		p.Skins[state] = skin
	}
	if !p.Skins["Default"].Present {
		return p, fmt.Errorf("%s requires the unrepresented primitive insert caret profile", s.Name)
	}
	return p, nil
}
