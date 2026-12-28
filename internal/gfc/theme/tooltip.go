package theme

import (
	"fmt"
	"math"
)

type StaticToolTipMetrics struct {
	Margin               [4]int
	MaxWidth, MaxHeight  int
	ShowDelay, HideDelay int
	Face                 FontFace
	Foreground, Shadow   [4]uint8
	ShadowDraw           bool
}

func (s Style) StandardToolTip() (Style, error) {
	if s.registry == nil {
		return Style{}, fmt.Errorf("tooltip requires an active theme")
	}
	style, err := s.registry.Lookup("GFC_Control_StandardToolTip_Style")
	if err != nil {
		return Style{}, err
	}
	if style == nil {
		return Style{}, fmt.Errorf("missing standard tooltip style")
	}
	return *style, nil
}

func (s Style) StaticToolTipMetrics() (StaticToolTipMetrics, error) {
	return s.toolTipMetrics(true)
}

func (s Style) ControlToolTipMetrics() (StaticToolTipMetrics, error) {
	return s.toolTipMetrics(false)
}

func (s Style) toolTipMetrics(staticHelp bool) (m StaticToolTipMetrics, err error) {
	if s.registry == nil {
		return m, fmt.Errorf("tooltip has no mounted theme")
	}
	for key, dst := range map[string]*int{
		"GFC_Control_ToolTip_Size_MaxWidth":  &m.MaxWidth,
		"GFC_Control_ToolTip_Size_MaxHeight": &m.MaxHeight,
		"GFC_Control_Delay_ToolTipShow":      &m.ShowDelay,
		"GFC_Control_Delay_ToolTipHide":      &m.HideDelay,
	} {
		v, e := s.registry.resolve(s.Name, key)
		if e != nil {
			return m, e
		}
		*dst, e = integer(v)
		if e != nil || *dst < 0 || *dst > math.MaxInt32 {
			return m, fmt.Errorf("invalid %s in %s", key, s.Name)
		}
	}
	v, err := s.registry.resolve(s.Name, "GFC_Control_ToolTip_Size_ExtraMargin")
	if err != nil {
		return m, err
	}
	if m.Margin, err = margin(v); err != nil {
		return m, err
	}

	if staticHelp {
		m.Face, err = s.NumericFont(3, "")
	} else {
		m.Face, err = s.registry.fontFace(s.Name, "GFC_Control_ToolTip_Font_Text")
	}
	if err != nil {
		return m, err
	}
	if m.Foreground, err = s.Color("GFC_Control_ToolTip_Color_Text"); err != nil {
		return m, err
	}
	if m.Shadow, err = s.Color("GFC_Control_ToolTip_Color_TextShadow"); err != nil {
		return m, err
	}
	m.ShadowDraw, err = s.captionShadow("GFC_Control_ToolTip_Combine_TextShadow_Dest")
	return m, err
}
