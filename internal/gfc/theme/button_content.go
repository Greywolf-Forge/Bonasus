package theme

import (
	"fmt"
	"image"

	"bonasusx5/internal/gfc/caption"
)

type ButtonContent struct {
	Border, Extra                                    [4]int
	TextOffset, ContentOffset, PressText, PressImage image.Point
	Spacing                                          int
	TextSide, TextVertical                           string
}

func (s Style) buttonFlag(key string) (string, error) {
	v, e := s.registry.resolve(s.Name, "GFC_Control_Button_Flag_"+key)
	if e != nil {
		return "", e
	}
	if v.kind == numberValue && v.name == "0" {
		return "", nil
	}
	names, e := atoms(v, "GFlags")
	if e != nil || len(names) != 2 || names[0] != "GButtonCtrl" {
		return "", fmt.Errorf("unsupported button flag %s on %s", key, s.Name)
	}
	return names[1], nil
}

func (s Style) ButtonContent() (g ButtonContent, err error) {
	if s.registry == nil {
		return g, fmt.Errorf("button content has no active theme")
	}
	border, err := s.ButtonBorder()
	if err != nil {
		return g, err
	}
	for i, n := range border {
		g.Border[i] = int(n)
	}
	v, err := s.registry.resolve(s.Name, "GFC_Control_Button_Size_ExtraMargin")
	if err != nil {
		return g, err
	}
	if g.Extra, err = margin(v); err != nil {
		return g, err
	}
	pos := func(k string) (image.Point, error) { p, e := s.buttonPoint(k); return image.Pt(p[0], p[1]), e }
	if g.TextOffset, err = pos("TextOffset"); err != nil {
		return g, err
	}
	if g.ContentOffset, err = pos("ContentOffset"); err != nil {
		return g, err
	}
	if g.Spacing, err = s.ButtonItemSpace(); err != nil {
		return g, err
	}
	if g.TextSide, err = s.buttonFlag("Text_HAlign"); err != nil {
		return g, err
	}
	if g.TextVertical, err = s.buttonFlag("Text_VAlign"); err != nil {
		return g, err
	}
	down, err := s.buttonFlag("DownOffset")
	if err != nil {
		return g, err
	}
	switch down {
	case "", "GFC_CF_BUTTON_DOWNOFFSET_NONE":
	case "GFC_CF_BUTTON_DOWNOFFSET_CONTENT":
		g.PressText, err = pos("DownOffset_Content")
		g.PressImage = g.PressText
	case "GFC_CF_BUTTON_DOWNOFFSET_TEXT":
		g.PressText, err = pos("DownOffset_Text")
	case "GFC_CF_BUTTON_DOWNOFFSET_IMAGE":
		g.PressImage, err = pos("DownOffset_Image")
	default:
		return g, fmt.Errorf("unsupported button down offset %s", down)
	}
	return g, err
}

func (g ButtonContent) ImageText(text, bitmap image.Point) (label, icon, union image.Rectangle, err error) {
	icon = image.Rectangle{Max: bitmap}
	union = icon
	if text == (image.Point{}) {
		return
	}
	if g.TextVertical != "GFC_CF_BUTTON_TEXT_VCENTER" {
		return label, icon, union, fmt.Errorf("button image/text vertical placement %s", g.TextVertical)
	}
	q := image.Pt(0, bitmap.Y/2-text.Y/2)
	switch g.TextSide {
	case "GFC_CF_BUTTON_TEXT_LEFT":
		q.X = -text.X - g.Spacing
	case "GFC_CF_BUTTON_TEXT_RIGHT":
		q.X = bitmap.X + g.Spacing
	default:
		return label, icon, union, fmt.Errorf("button image/text horizontal placement %s", g.TextSide)
	}
	q = q.Add(g.TextOffset)
	label = image.Rectangle{Min: q, Max: q.Add(text)}
	union = union.Union(label)
	return
}

func (g ButtonContent) Place(size, text, bitmap image.Point, right, pressed bool) (clip, label, icon image.Rectangle, err error) {
	clip = image.Rectangle{Min: image.Pt(g.Border[0], g.Border[1]), Max: image.Pt(size.X-g.Border[2], size.Y-g.Border[3])}
	if clip.Empty() {
		return image.Rectangle{}, label, icon, nil
	}
	inner := image.Rectangle{Min: clip.Min.Add(image.Pt(g.Extra[0], g.Extra[1])), Max: clip.Max.Sub(image.Pt(g.Extra[2], g.Extra[3]))}
	if inner.Empty() {
		return clip, label, icon, nil
	}
	base := inner.Min.Add(image.Pt(g.ContentOffset.X, 0))
	if bitmap == (image.Point{}) {
		if text == (image.Point{}) {
			return clip, label, icon, nil
		}
		if right {
			base.X += inner.Dx() - text.X
		}
		base.Y += (inner.Dy()+1)/2 - (text.Y+1)/2
		base = base.Add(g.TextOffset)
		label = image.Rectangle{Min: base, Max: base.Add(text)}
	} else {
		var union image.Rectangle
		label, icon, union, err = g.ImageText(text, bitmap)
		if err != nil {
			return clip, label, icon, err
		}
		if right {
			base.X += inner.Dx() - union.Dx()
		}
		base.Y += (inner.Dy()+1)/2 - (union.Dy()+1)/2
		base = base.Sub(union.Min)
		icon = icon.Add(base)
		if !label.Empty() {
			label = label.Add(base)
		}
	}
	if pressed {
		if !label.Empty() {
			label = label.Add(g.PressText)
		}
		if !icon.Empty() {
			icon = icon.Add(g.PressImage)
		}
	}
	return clip, label, icon, nil
}

func (g ButtonContent) AvailableText(size, bitmap image.Point) (image.Point, error) {
	available := image.Pt(size.X-g.Border[0]-g.Border[2]-g.Extra[0]-g.Extra[2], size.Y-g.Border[1]-g.Border[3]-g.Extra[1]-g.Extra[3])
	if bitmap.X > 0 && bitmap.Y > 0 {
		switch g.TextSide {
		case "GFC_CF_BUTTON_TEXT_LEFT", "GFC_CF_BUTTON_TEXT_RIGHT":
			available.X -= bitmap.X + g.Spacing
		default:
			return image.Point{}, fmt.Errorf("button q4 available text side %s", g.TextSide)
		}
	}
	return available, nil
}

func textCrop(prefix, crop, marker string) (caption.CropMode, bool, error) {
	mode := caption.CropMode{}
	switch crop {
	case "", prefix + "NONE":
		return mode, false, nil
	case prefix + "CHAR":
	case prefix + "WORD":
		mode.Word = true
	default:
		return mode, false, fmt.Errorf("unknown crop policy %q", crop)
	}
	switch marker {
	case "", prefix + "DOTTED":
		mode.Dotted = true
	case prefix + "DOTTED_OFF":
	default:
		return mode, false, fmt.Errorf("unknown crop marker %q", marker)
	}
	return mode, true, nil
}

func (s Style) PanelTitleCrop() (caption.CropMode, bool, error) {
	crop, err := s.flagName("GFC_Control_Panel_Flag_Title_Crop")
	if err != nil {
		return caption.CropMode{}, false, err
	}
	marker, err := s.flagName("GFC_Control_Panel_Flag_Title_CropDotted")
	if err != nil {
		return caption.CropMode{}, false, err
	}
	return textCrop("GFC_CF_PANEL_TITLE_CROP_", crop, marker)
}

func (s Style) ButtonCrop() (caption.CropMode, bool, error) {
	crop, err := s.buttonFlag("Crop")
	if err != nil {
		return caption.CropMode{}, false, err
	}
	dotted, err := s.buttonFlag("CropDotted")
	if err != nil {
		return caption.CropMode{}, false, err
	}
	mode, on, err := textCrop("GFC_CF_BUTTON_CROP_", crop, dotted)
	if err != nil || !on {
		return mode, on, err
	}
	for _, field := range []struct{ key, ordinary string }{{"Multiline", "GFC_CF_BUTTON_MULTILINE_OFF"}, {"Just", "GFC_CF_BUTTON_JUST_LEFT"}} {
		flag, err := s.buttonFlag(field.key)
		if err != nil {
			return mode, false, err
		}
		if flag != "" && flag != field.ordinary {
			return mode, false, fmt.Errorf("ordinary crop requires single left-aligned line: %s=%s", field.key, flag)
		}
	}

	return mode, true, nil
}
