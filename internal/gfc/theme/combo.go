package theme

import (
	"errors"
	"fmt"
	"math"
)

func (s Style) ComboHeight() (int32, error) {
	if s.registry == nil {
		return 0, errors.New("combo has no active theme")
	}
	v, err := s.registry.resolve(s.Name, "GFC_Control_ComboBox_Size_Default")
	if err != nil {
		return 0, err
	}
	a, err := vector(v, "GSize", 2)
	if err != nil {
		return 0, err
	}
	height, err := integer(a[1])
	if err != nil {
		return 0, err
	}
	if height < 0 || height > math.MaxInt32 {
		return 0, errors.New("invalid combo height")
	}
	return int32(height), nil
}

func (s Style) ComboButton() (Style, int32, int32, [4]int, error) {
	var zero [4]int
	val, err := s.registry.resolve(s.Name, "GFC_Control_ComboBox_StyleId_PopupButton")
	if err != nil {
		return Style{}, 0, 0, zero, err
	}
	name, err := atoms(val, "GPropertyId")
	if err != nil || len(name) != 1 {
		return Style{}, 0, 0, zero, errors.New("invalid combo popup button style")
	}
	btn, err := s.registry.Lookup(name[0])
	if err != nil {
		return Style{}, 0, 0, zero, err
	}
	if btn == nil {
		return Style{}, 0, 0, zero, errors.New("unresolved combo button style")
	}
	size, err := btn.buttonDefault()
	if err != nil {
		return Style{}, 0, 0, zero, err
	}
	val, err = s.registry.resolve(s.Name, "GFC_Control_ComboBox_Size_TextMargin")
	if err != nil {
		return Style{}, 0, 0, zero, err
	}
	m, err := margin(val)
	return *btn, size[0], size[1], m, err
}

func (s Style) buttonDefault() ([2]int32, error) {
	return s.buttonSize("Default")
}

func (s Style) buttonSize(field string) ([2]int32, error) {
	val, err := s.registry.resolve(s.Name, "GFC_Control_Button_Size_"+field)
	if err != nil {
		return [2]int32{}, err
	}
	vec, err := vector(val, "GSize", 2)
	if err != nil {
		return [2]int32{}, err
	}
	var size [2]int32
	for i, n := range vec {
		v, err := integer(n)
		if err != nil || v < 0 || v > math.MaxInt32 {
			return [2]int32{}, errors.New("invalid button dimensions")
		}
		size[i] = int32(v)
	}
	return size, nil
}

func (s Style) ComboCaption(state string) (PanelTitleCaption, error) {
	return s.comboCaption(state, "Default")
}

func (s Style) comboCaption(state, font string) (c PanelTitleCaption, err error) {
	c.Face, err = s.registry.fontFace(s.Name, "GFC_Control_ComboBox_Font_"+font)
	if err != nil {
		return
	}
	c.Foreground, err = s.Color("GFC_Control_ComboBox_Color_ViewItem_Text_" + state)
	if err != nil {
		return
	}
	c.Shadow, err = s.Color("GFC_Control_ComboBox_Color_ViewItem_TextShadow_" + state)
	if err != nil {
		return
	}
	c.ShadowDraw, err = s.captionShadow("GFC_Control_ComboBox_Combine_ViewItem_TextShadow_" + state + "_Dest")
	return
}

func (s Style) StandardCombo() (Style, error) {
	return s.comboStyle("GFC_Control_StandardComboBox_Style")
}

func (s Style) FlatCombo() (Style, error) {
	return s.comboStyle("GFC_Control_FlatComboBox_Style")
}

func (s Style) comboStyle(name string) (Style, error) {
	if s.registry == nil {
		return Style{}, errors.New("popup Combo requires an active theme")
	}
	combo, err := s.registry.Lookup(name)
	if err != nil {
		return Style{}, err
	}
	if combo == nil {
		return Style{}, fmt.Errorf("missing Combo theme %s", name)
	}
	return *combo, nil
}

type ComboTextMetrics struct {
	Fonts                     [2]FontFace
	TextMargin, ContentMargin [4]int
	Minimum                   int32
}

func (s Style) ComboFonts() (out [2]FontFace, err error) {
	for i, name := range []string{"Default", "Select"} {
		out[i], err = s.registry.fontFace(s.Name, "GFC_Control_ComboBox_Font_"+name)
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

func (s Style) ComboTextMetrics() (ComboTextMetrics, error) {
	return s.comboTextMetrics("ViewItem")
}

func (s Style) comboTextMetrics(role string) (out ComboTextMetrics, err error) {
	if s.registry == nil {
		return out, errors.New("Combo text has no active theme")
	}
	out.Fonts, err = s.ComboFonts()
	if err != nil {
		return out, err
	}
	for key, dst := range map[string]*[4]int{"TextMargin": &out.TextMargin, role + "_ContentMargin": &out.ContentMargin} {
		v, e := s.registry.resolve(s.Name, "GFC_Control_ComboBox_Size_"+key)
		if e != nil {
			return out, e
		}
		*dst, e = margin(v)
		if e != nil {
			return out, e
		}
	}
	v, err := s.registry.resolve(s.Name, "GFC_Control_ComboBox_Size_TextMinimum")
	if err != nil {
		return out, err
	}
	minimum, err := integer(v)
	if err != nil {
		return out, err
	}
	if minimum < 0 || minimum > math.MaxInt32 {
		return out, errors.New("invalid Combo text minimum")
	}
	out.Minimum = int32(minimum)
	return out, nil
}

type ComboViewState struct {
	Disabled, Hovered, Focused, PopupOpen bool
}

type ComboViewPaint struct {
	BitmapState string
	Layers      []PanelLayer
	Caption     PanelTitleCaption
}

func (s Style) ComboViewPaint(state ComboViewState) (out ComboViewPaint, err error) {
	if s.registry == nil {
		return out, errors.New("Combo ViewItem has no active theme")
	}
	color, font := "Default", "Default"
	if state.Hovered {
		color = "Rollover"
	}
	if state.Focused {
		color, font = "Select", "Select"
	}
	if state.Disabled {
		color = "Disable"
	}
	out.BitmapState = color
	if state.Focused && state.Hovered {
		out.BitmapState = "SelectRollover"
	}
	if state.PopupOpen {
		out.BitmapState = "Popupselect"
	}
	if state.Disabled {
		out.BitmapState = "Disable"
	}
	key := "GFC_CtrlTheme_Bitmap_Control_ComboBox_Skin_ViewItem_" + out.BitmapState
	raw, err := s.registry.resolve(s.Name, key)
	if err != nil {
		return out, err
	}

	if raw.kind == numberValue && raw.name == "0" {
		return out, fmt.Errorf("Combo ViewItem %s NULL skin requires source primitive Inner combine", out.BitmapState)
	}
	out.Layers, err = s.BitmapLayers(key)
	if err == nil {
		out.Caption, err = s.comboCaption(color, font)
	}
	return out, err
}
