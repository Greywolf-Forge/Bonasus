package theme

import (
	"errors"
	"fmt"
	"math"
)

type PanelTitleGeometry struct {
	Border, Label               Style
	Position                    string
	Margin, Extra, Inset, Frame [4]int
	EmptyBorder, NoInner        bool
	Side, Align                 string
}

func (s Style) reference(key string) (Style, error) {
	v, e := s.registry.resolve(s.Name, key)
	if e != nil {
		return Style{}, e
	}
	names, e := atoms(v, "GPropertyId")
	if e != nil || len(names) != 1 {
		return Style{}, fmt.Errorf("invalid %s reference", key)
	}
	st, e := s.registry.Lookup(names[0])
	if e != nil {
		return Style{}, e
	}
	if st == nil {
		return Style{}, fmt.Errorf("missing referenced style %s", names[0])
	}
	return *st, nil
}
func (s Style) flagName(key string) (string, error) {
	v, e := s.registry.resolve(s.Name, key)
	if e != nil {
		return "", e
	}
	if v.kind == numberValue && v.name == "0" {
		return "", nil
	}
	a, e := atoms(v, "GFlags")
	if e != nil || len(a) != 2 || a[0] != "GPanelCtrl" {
		return "", fmt.Errorf("invalid %s flags", key)
	}
	return a[1], nil
}

func (s Style) panelTitlePosition() (string, error) {
	pos, err := s.flagName("GFC_Control_Panel_Flag_Title_Pos")
	if err != nil {
		return "", err
	}
	switch pos {
	case "":
		return "", nil
	case "GFC_CF_PANEL_TITLE_POS_CENTER":
		return "Center", nil
	case "GFC_CF_PANEL_TITLE_POS_OUTSIDE":
		return "Outside", nil
	case "GFC_CF_PANEL_TITLE_POS_INSIDE":
		return "Inside", nil
	default:
		return "", fmt.Errorf("unknown panel title position %s", pos)
	}
}

func (s Style) PanelTitleGeometry() (g PanelTitleGeometry, e error) {
	if s.registry == nil {
		return
	}
	no, e := s.flagName("GFC_Control_Panel_Flag_NoInnerFill")
	if e != nil {
		return g, e
	}
	if no != "" && no != "GFC_CF_PANEL_NOINNERFILL" {
		return g, fmt.Errorf("unknown panel inner fill flag %s", no)
	}
	g.NoInner = no == "GFC_CF_PANEL_NOINNERFILL"
	no, e = s.flagName("GFC_Control_Panel_Flag_NoBorder")
	if e != nil || no == "GFC_CF_PANEL_NOBORDER" {
		return g, e
	}
	if no != "" {
		return g, fmt.Errorf("unknown panel border flag %s", no)
	}
	g.Border, e = s.reference("GFC_Control_Panel_StyleId_Border")
	if e != nil {
		return g, e
	}
	render, ok, e := g.Border.registry.find(g.Border.Name, "GFC_Control_Renderer_Control")
	if e != nil {
		return g, e
	}
	if !ok {
		return g, fmt.Errorf("%s has no border paint provider", g.Border.Name)
	}
	g.EmptyBorder = render.name == "GFC_CtrlTheme_Bitmap_Control_Border_Renderer_ControlEmpty"
	g.Position, e = s.panelTitlePosition()
	if e != nil {
		return g, e
	}
	if g.Position != "" {
		g.Side, e = s.flagName("GFC_Control_Panel_Flag_Title_Loc")
		if e != nil {
			return g, e
		}
		g.Align, e = s.flagName("GFC_Control_Panel_Flag_Title_Just")
		if e != nil {
			return g, e
		}
		g.Label, e = g.Border.reference("GFC_Control_Border_StyleId_Title_" + g.Position)
		if e != nil {
			return g, e
		}
	}
	for _, field := range []struct {
		key string
		out *[4]int
	}{
		{"Margin", &g.Margin},
		{"ExtraMargin", &g.Extra},
		{"TitleInsetMargin_" + g.Position, &g.Inset},
		{"TitleBorderMargin_" + g.Position, &g.Frame},
	} {
		if g.Position == "" && (field.out == &g.Inset || field.out == &g.Frame) {
			continue
		}
		key, out := field.key, field.out
		v, e := g.Border.registry.resolve(g.Border.Name, "GFC_Control_Border_Size_"+key)
		if e != nil {
			return g, e
		}
		*out, e = margin(v)
		if e != nil {
			return g, e
		}
		for _, n := range *out {
			if n > math.MaxInt32 {
				return g, errors.New("border margin exceeds signed coordinates")
			}
		}
	}
	return g, nil
}

func (g PanelTitleGeometry) Insets(height int) ([4]int, error) {
	r := g.Margin
	if height >= 0 && g.Label.Name != "" && g.Side == "GFC_CF_PANEL_TITLE_LOC_TOP" {
		top := height + g.Frame[1] + g.Frame[3] + g.Inset[1]
		if g.Position == "Outside" {
			top += g.Inset[3]
		}
		if g.Position == "Center" {
			r[1] = max(r[1], top)
		} else {
			r[1] += top
		}
	}
	for i := range r {
		r[i] += g.Extra[i]
		if r[i] < 0 || r[i] > math.MaxInt32 {
			return r, errors.New("panel nonclient exceeds signed coordinates")
		}
	}
	return r, nil
}
func (s Style) PanelClientInsets(titleHeight int) ([4]int, error) {
	g, e := s.PanelTitleGeometry()
	if e != nil {
		return [4]int{}, e
	}
	return g.Insets(titleHeight)
}

func (g PanelTitleGeometry) TitleRegion(width, height int) (x, y, w, h int, err error) {
	if g.Side != "GFC_CF_PANEL_TITLE_LOC_TOP" || g.Align != "GFC_CF_PANEL_TITLE_JUST_BEGIN" {
		err = fmt.Errorf("panel title position %s/%s", g.Side, g.Align)
		return
	}
	x = g.Inset[0] + g.Frame[0]
	y = g.Inset[1] + g.Frame[1]
	r := width - g.Inset[2] - g.Frame[2]
	b := height - g.Margin[3] - g.Frame[3]
	if g.Position != "Outside" {
		x += g.Margin[0]
		r -= g.Margin[2]
	} else {
		b -= g.Margin[1]
	}
	if g.Position == "Inside" {
		y += g.Margin[1]
	}
	w = max(0, r-x)
	h = max(0, b-y)
	return
}

type PanelTitleCaption struct {
	Face               FontFace
	Foreground, Shadow [4]uint8
	Offset             [2]int
	ShadowDraw         bool
}

func (s Style) TitleCaption(state string) (c PanelTitleCaption, e error) {
	c.Face, e = s.registry.fontFace(s.Name, "GFC_Control_Label_Font_Text_"+state)
	if e != nil {
		return
	}
	c.Foreground, e = s.Color("GFC_Control_Label_Color_Text_" + state)
	if e != nil {
		return
	}
	c.Shadow, e = s.Color("GFC_Control_Label_Color_TextShadow_" + state)
	if e != nil {
		return
	}
	c.ShadowDraw, e = s.captionShadow("GFC_Control_Label_Combine_TextShadow_" + state + "_Dest")
	if e != nil {
		return
	}
	_, _, c.Offset, e = s.AttachmentBox(false)
	return
}
func (s Style) captionShadow(key string) (bool, error) {
	z, err := s.registry.resolve(s.Name, key)
	if err != nil {
		return false, err
	}
	if z.kind == numberValue && z.name == "0" {
		return false, nil
	}
	a, err := atoms(z, "GColorCombine")
	if err != nil || len(a) != 2 {
		return false, errors.New("invalid caption shadow composition")
	}
	return a[0] != "Disable" || a[1] != "Disable", nil
}

func (s Style) PanelInner(state string) ([]PanelLayer, error) {
	return s.BitmapLayers("GFC_CtrlTheme_Bitmap_Control_Panel_Skin_Inner_" + state)
}
