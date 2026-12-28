package theme

import (
	"errors"
	"fmt"
	"math"
)

type ComboPopupLimits struct {
	Ordinary, Up                 bool
	Margin                       [4]int
	Percent, Rows, MinScrollRows int
}

func (s Style) ComboPopupUsesButtonWidth() (bool, error) {
	limits, err := s.ComboPopupLimits()
	return limits.Ordinary, err
}

func (s Style) ComboPopupLimits() (limits ComboPopupLimits, err error) {
	if s.registry == nil {
		return limits, errors.New("Combo popup has no active theme")
	}
	const key = "GFC_Control_ComboBox_Flag_Popup_VStyle"
	if _, ok, err := s.registry.find(s.Name, key); err != nil || !ok {
		return limits, err
	}
	v, err := s.registry.resolve(s.Name, key)
	if err != nil {
		return limits, err
	}
	if v.kind == numberValue {
		return limits, nil
	}
	flags, err := atoms(v, "GFlags")
	if err != nil {
		return limits, err
	}
	if len(flags) != 2 || flags[0] != "GComboBoxCtrl" {
		return limits, nil
	}
	var field string
	switch flags[1] {
	case "GFC_CF_COMBOBOX_POPUP_DOWN":
		field = "PopupDownMargin"
	case "GFC_CF_COMBOBOX_POPUP_UP":
		field = "PopupUpMargin"
	default:
		return limits, nil
	}
	keyMargin := "GFC_Control_ComboBox_Size_" + field

	if _, ok, e := s.registry.find(s.Name, keyMargin); e != nil {
		return limits, e
	} else if ok {
		raw, e := s.registry.resolve(s.Name, keyMargin)
		if e != nil {
			return limits, e
		}
		limits.Margin, e = margin(raw)
		if e != nil {
			return limits, e
		}
	}
	limits.Ordinary = limits.Margin[0] == 0 && limits.Margin[2] == 0
	if !limits.Ordinary {
		return limits, nil
	}
	limits.Up = field == "PopupUpMargin"

	percent, items, scrollPercent, scrollItems := 25, 0, 5, 5
	for _, v := range []struct {
		name string
		dst  *int
	}{
		{"MaxScreenPercent", &percent}, {"MaxItemCount", &items},
		{"MinScrollScreenPercent", &scrollPercent}, {"MinScrollItemCount", &scrollItems},
	} {
		k := "GFC_Control_ComboBox_Size_UpDownPopup_" + v.name
		if _, ok, e := s.registry.find(s.Name, k); e != nil {
			return limits, e
		} else if !ok {
			continue
		}
		raw, e := s.registry.resolve(s.Name, k)
		if e != nil {
			return limits, e
		}
		n, e := integer(raw)
		if e != nil || n < 0 || n > math.MaxInt32 {
			return limits, fmt.Errorf("invalid Combo popup limit %s", k)
		}
		*v.dst = n
	}
	limits.Percent = max(5, percent, scrollPercent)
	if items > 0 {
		limits.Rows = max(items, scrollItems)
	}
	limits.MinScrollRows = scrollItems
	return limits, nil
}

func (v ComboPopupLimits) PageHeight(screen, top, bottom, row, frame int) int {
	if !v.Ordinary || screen <= 0 || row <= 0 || frame < 0 {
		return 0
	}
	above, below := top+v.Margin[1], screen-bottom+v.Margin[3]
	budget := min(int(int64(screen)*int64(v.Percent)/100), max(above, below))
	rows := max(budget/row, v.MinScrollRows+1)
	if v.Rows > 0 {
		rows = min(rows, v.Rows)
	}
	if frame >= screen || rows > (screen-frame)/row {
		return screen
	}
	return rows*row + frame
}

func (v ComboPopupLimits) Top(screen, top, bottom, outer, frame int) int {
	top += v.Margin[1]
	bottom -= v.Margin[3]
	above, below := top, screen-bottom
	up := v.Up
	if up && outer-frame > above && below > above {
		up = false
	} else if !up && outer-frame > below && above > below {
		up = true
	}
	y := bottom
	if up {
		y = top - outer
	}
	return max(0, min(screen-outer, y))
}

func (s Style) ComboPopupTable() (Style, error) {
	if s.registry == nil {
		return Style{}, errors.New("Combo popup has no active theme")
	}
	return s.reference("GFC_Control_ComboBox_StyleId_PopupBoxTable")
}

func (s Style) ComboPopupTextMetrics() (ComboTextMetrics, error) {
	if s.registry == nil {
		return ComboTextMetrics{}, errors.New("Combo popup text has no active theme")
	}
	return s.comboTextMetrics("PopupItem")
}

type ComboPopupItemPaint struct {
	BitmapState          string
	Layers               []PanelLayer
	Caption              PanelTitleCaption
	TextUsesColorAlpha   bool
	ShadowUsesColorAlpha bool
}

func (s Style) ComboPopupPaint(disabled, selectBit bool) (out ComboPopupItemPaint, err error) {
	if s.registry == nil {
		return out, errors.New("Combo PopupItem has no active theme")
	}
	index := 0
	font := "Default"
	if selectBit {
		index = 1
		font = "Select"
	}
	if disabled {
		index += 2
	}
	out.BitmapState = [4]string{"Default", "Select", "Disable", "DisableSelect"}[index]
	key := "GFC_CtrlTheme_Bitmap_Control_ComboBox_Skin_PopupItem_" + out.BitmapState
	raw, err := s.registry.resolve(s.Name, key)
	if err != nil {
		return out, err
	}

	if raw.kind == numberValue && raw.name == "0" {
		return out, fmt.Errorf("Combo PopupItem %s NULL skin requires source primitive Inner combine", out.BitmapState)
	}
	if out.Layers, err = s.BitmapLayers(key); err != nil {
		return out, err
	}

	prefix := "GFC_Control_ComboBox_Combine_PopupItem_Text_" + out.BitmapState
	out.TextUsesColorAlpha, err = s.comboPopupAlpha(prefix)
	if err != nil {
		return out, err
	}
	out.Caption.Face, err = s.registry.fontFace(s.Name, "GFC_Control_ComboBox_Font_"+font)
	if err != nil {
		return out, err
	}
	out.Caption.Foreground, err = s.Color("GFC_Control_ComboBox_Color_PopupItem_Text_" + out.BitmapState)
	if err != nil {
		return out, err
	}
	out.Caption.Shadow, err = s.Color("GFC_Control_ComboBox_Color_PopupItem_TextShadow_" + out.BitmapState)
	if err != nil {
		return out, err
	}

	prefix = "GFC_Control_ComboBox_Combine_PopupItem_TextShadow_" + out.BitmapState
	out.Caption.ShadowDraw, err = s.captionShadow(prefix + "_Dest")
	if err == nil && out.Caption.ShadowDraw {
		out.ShadowUsesColorAlpha, err = s.comboPopupAlpha(prefix)
	}
	return out, err
}

func (s Style) comboPopupAlpha(prefix string) (bool, error) {
	dest, err := s.registry.resolve(s.Name, prefix+"_Dest")
	if err != nil {
		return false, err
	}
	d, err := atoms(dest, "GColorCombine")
	if err != nil || len(d) != 2 || d[0] != "BlendSource" || d[1] != "Disable" {
		return false, fmt.Errorf("unsupported Combo PopupItem text destination combine %v", d)
	}
	factor, err := s.registry.resolve(s.Name, prefix+"_Factor")
	if err != nil {
		return false, err
	}
	f, err := atoms(factor, "GColorCombine")
	if err != nil || len(f) != 2 || f[0] != "Factor" || (f[1] != "Source" && f[1] != "Modulate") {
		return false, fmt.Errorf("unsupported Combo PopupItem text factor combine %v", f)
	}
	return f[1] == "Modulate", nil
}
