// SPDX-License-Identifier: MIT
package theme

import (
	"fmt"
	"math"
	"slices"
)

type FileControlStyles struct {
	Main, Window, Label, Edit, Button, Combo Style
	Tables                                   [2]Style
	TableMetrics                             [2]TableMetrics
	MainTitle, EditFace, ComboFace           FontFace
}

func (r *Registry) FileControlStyles(inGame bool) (p FileControlStyles, err error) {
	if r == nil {
		return p, fmt.Errorf("file chooser requires an active theme")
	}
	need := func(key string, dst *Style) error {
		value, e := r.Lookup(key)
		if e != nil {
			return e
		}
		if value == nil {
			return fmt.Errorf("missing file chooser style %s", key)
		}
		*dst = *value
		return nil
	}
	for _, item := range []struct {
		key string
		dst *Style
	}{
		{"GFC_Control_StandardLabel_Style", &p.Label},
		{"GFC_Control_StandardEdit_Style", &p.Edit},
		{"GFC_Control_StandardButton_Style", &p.Button},
		{"GFC_Control_StandardComboBox_Style", &p.Combo},
	} {
		if err = need(item.key, item.dst); err != nil {
			return p, err
		}
	}
	for i, key := range [...]string{"GFC_Control_StandardTreeTable_Style", "GFC_Control_StandardTable_Style"} {
		if err = need(key, &p.Tables[i]); err != nil {
			return p, err
		}
		p.TableMetrics[i], err = p.Tables[i].TableMetrics()
		if err != nil {
			return p, err
		}
	}
	if inGame {
		if err = need("GFC_Control_StandardWindow_Style", &p.Window); err != nil {
			return p, err
		}
	} else {
		if err = need("SF_CtrlTheme_Civ4_Control_Panel_Main_Style", &p.Main); err != nil {
			return p, err
		}
		p.MainTitle, err = r.fontFace("", "SF_CtrlTheme_Civ4_Control_Font_Size4_Bold")
		if err != nil {
			return p, err
		}
	}
	p.EditFace, err = p.Edit.EditFont()
	if err != nil {
		return p, err
	}
	p.ComboFace, err = r.fontFace(p.Combo.Name, "GFC_Control_ComboBox_Font_Default")
	return p, err
}

func (s Style) StandardEdit() (Style, FontFace, error) {
	if s.registry == nil {
		return Style{}, FontFace{}, fmt.Errorf("style %q has no active Edit theme", s.Name)
	}
	edit, err := s.registry.Lookup("GFC_Control_StandardEdit_Style")
	if err != nil {
		return Style{}, FontFace{}, err
	}
	if edit == nil {
		return Style{}, FontFace{}, fmt.Errorf("missing GFC_Control_StandardEdit_Style")
	}
	face, err := edit.EditFont()
	return *edit, face, err
}

func (s Style) EditFont() (FontFace, error) {
	if s.registry == nil {
		return FontFace{}, fmt.Errorf("style %q has no active Edit theme", s.Name)
	}
	return s.registry.fontFace(s.Name, "GFC_Control_Edit_Font_Text")
}

type EditGeometry struct {
	Inner, Border [4]int32
	Default       [2]int32
}

func (s Style) EditGeometry() (g EditGeometry, err error) {
	border, err := s.reference("GFC_Control_Edit_StyleId_Border")
	if err != nil {
		return g, err
	}
	for _, v := range []struct {
		style Style
		key   string
		dst   *[4]int32
	}{
		{s, "GFC_Control_Edit_Size_ViewMargin", &g.Inner}, {s, "GFC_Control_Edit_Size_PageMargin", &g.Inner},
		{border, "GFC_Control_Border_Size_Margin", &g.Border},
	} {
		raw, e := v.style.registry.resolve(v.style.Name, v.key)
		if e != nil {
			return g, e
		}
		side, e := margin(raw)
		if e != nil {
			return g, e
		}
		for i, n := range side {
			if n > math.MaxInt32 {
				return g, fmt.Errorf("edit margin exceeds GFC coordinate range")
			}
			v.dst[i] = max(v.dst[i], int32(n))
		}
	}
	raw, err := s.registry.resolve(s.Name, "GFC_Control_Edit_Size_Default")
	if err != nil {
		return g, err
	}
	size, err := vector(raw, "GSize", 2)
	if err != nil {
		return g, err
	}
	for i, v := range size {
		n, e := integer(v)
		if e != nil || n < 0 || n > math.MaxInt32 {
			return g, fmt.Errorf("invalid default edit size")
		}
		g.Default[i] = int32(n)
	}
	for i, n := range g.Inner {
		if int64(n)+int64(g.Border[i]) > math.MaxInt32 {
			return g, fmt.Errorf("edit content inset exceeds GFC coordinate range")
		}
	}
	return g, nil
}

func (g EditGeometry) Insets() (out [4]int32) {
	for i, n := range g.Inner {
		out[i] = n + g.Border[i]
	}
	return out
}

func (g EditGeometry) Preferred(textWidth, textHeight int64) (int64, int64) {
	width := max(textWidth+int64(g.Inner[0])+int64(g.Inner[2]), int64(g.Default[0]))
	height := max(textHeight+int64(g.Inner[1])+int64(g.Inner[3]), int64(g.Default[1]))
	return width + int64(g.Border[0]) + int64(g.Border[2]), height + int64(g.Border[1]) + int64(g.Border[3])
}

type EditState struct {
	Focused, WindowActive, Disabled bool
}

type EditPaint struct {
	Layers                        []PanelLayer
	Text, SelectedText, Selection [4]uint8
}

func (s Style) EditPaint(state EditState, geometry EditGeometry) (p EditPaint, err error) {
	inner, edge, selected := "Default", "Default", "Select"
	if !state.Focused {
		inner, edge, selected = "Inactive", "Inactive", "InactiveSelect"
	}
	if !state.WindowActive {
		edge = "Winoff"
	}
	if state.Disabled {
		inner, selected = "Disable", "DisableSelect"
		if edge == "Default" {
			edge = "Disable"
		} else {
			edge += "Disable"
		}
	}
	border, err := s.reference("GFC_Control_Edit_StyleId_Border")
	if err != nil {
		return p, err
	}
	fill, err := s.BitmapLayers("GFC_CtrlTheme_Bitmap_Control_Edit_Skin_Inner_" + inner)
	if err != nil {
		return p, err
	}

	for _, layer := range fill {
		for i, value := range geometry.Border {
			layer.Indent[i] += int(value)
		}
		p.Layers = append(p.Layers, layer)
	}
	outer, err := border.BitmapLayers("GFC_CtrlTheme_Bitmap_Control_Border_Skin_Full_" + edge)
	if err != nil {
		return p, err
	}
	p.Layers = append(p.Layers, outer...)
	text := inner
	if !state.WindowActive && !state.Disabled {
		text, selected = "Inactive", "InactiveSelect"
	}
	for _, v := range []struct {
		key string
		to  *[4]uint8
	}{
		{"Text_" + text, &p.Text}, {"Text_" + selected, &p.SelectedText}, {"Select_" + text, &p.Selection},
	} {
		*v.to, err = s.Color("GFC_Control_Edit_Color_" + v.key)
		if err != nil {
			return p, err
		}
	}
	return p, nil
}

func (r *Registry) ChooserIcon(kind string) (PanelLayer, error) {
	if r == nil {
		return PanelLayer{}, fmt.Errorf("file chooser icons require an active theme")
	}
	const owner = "GFC_Control_DefaultControl_Style"
	bitmap, err := r.resolve(owner, "GFC_Control_Icon_"+kind+"_Small")
	if err != nil {
		return PanelLayer{}, err
	}
	return r.panelLayer(owner, value{fields: map[string]value{
		"Image": bitmap,
		"DestCombine": {kind: call, name: "GColorCombine", args: []value{
			{kind: symbolValue, name: "BlendSource"}, {kind: symbolValue, name: "Disable"},
		}},
	}})
}

func (r *Registry) ChooserIcons() (closed, open, file PanelLayer, err error) {
	for _, item := range []struct {
		key string
		dst *PanelLayer
	}{
		{"Folder_Close", &closed}, {"Folder_Open", &open}, {"File_Unknown", &file},
	} {
		*item.dst, err = r.ChooserIcon(item.key)
		if err != nil {
			return
		}
	}
	return
}

func (s Style) EditLimits() (data, characters int, multiline bool, err error) {

	if s.registry == nil {
		if s.Name != "" {
			return 0, 0, false, fmt.Errorf("unbound Edit style %q", s.Name)
		}
		return 2000, 32767, false, nil
	}
	for _, field := range []struct {
		key string
		dst *int
	}{{"MaxDataSize", &data}, {"MaxCharCount", &characters}} {
		raw, e := s.registry.resolve(s.Name, "GFC_Control_Edit_Size_"+field.key)
		if e != nil {
			return 0, 0, false, e
		}
		if *field.dst, e = integer(raw); e != nil {
			return 0, 0, false, e
		}
	}
	raw, e := s.registry.resolve(s.Name, "GFC_Control_Edit_Flag_Multiline")
	if e != nil {
		return 0, 0, false, e
	}
	if n, e := integer(raw); e != nil || n != 0 {
		flags, e := atoms(raw, "GFlags")
		if e != nil {
			return 0, 0, false, e
		}
		multiline = slices.Contains(flags, "GFC_CF_EDIT_MULTILINE")
	}
	if characters == 0 {
		characters = 32767
		if multiline {
			characters = 2000000
		}
	}
	return data, characters, multiline, nil
}
