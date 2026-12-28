package theme

import "fmt"

type FontFace struct {
	Family, Style, File string
	Size                int
	Alpha               bool `json:",omitempty"`
	Bold                bool `json:",omitempty"`
	Italic              bool `json:",omitempty"`
}

type fontKey struct {
	file, family, style string
	size                int
}

func (p *parser) registerFont(key string, v value) value {
	face, err := decodeFontFace(key, v)
	if err != nil {
		return v
	}
	id := fontKey{face.File, face.Family, face.Style, face.Size}
	if first, ok := p.fonts[id]; ok {
		return first
	}
	if p.fonts == nil {
		p.fonts = make(map[fontKey]value)
	}
	p.fonts[id] = v
	return v
}

func (r *Registry) NormalFont() (FontFace, error) {
	return r.fontFace("GFC_Control_DefaultControl_Style", "GFC_Control_Font_Normal")
}

func (r *Registry) fontFace(owner, key string) (FontFace, error) {
	v, e := r.resolve(owner, key)
	if e != nil {
		return FontFace{}, e
	}
	return decodeFontFace(key, v)
}

func decodeFontFace(key string, v value) (FontFace, error) {
	if v.kind != call || v.name != "GFont" {
		return FontFace{}, fmt.Errorf("%s font is %s", key, v.name)
	}

	var f FontFace
	args := v.args
	if len(args) >= 3 && args[2].kind == literal {
		if args[0].kind != literal {
			return f, fmt.Errorf("invalid font file")
		}
		f.File = args[0].name
		args = args[1:]
	}
	if len(args) < 3 || args[0].kind != literal || args[1].kind != literal || args[0].name == "" {
		return f, fmt.Errorf("invalid font family/style")
	}
	f.Family, f.Style = args[0].name, args[1].name
	var e error
	f.Size, e = integer(args[2])
	if e != nil || f.Size <= 0 {
		return f, fmt.Errorf("invalid font size %s", args[2].name)
	}

	if len(args) >= 4 && args[3].name == "GFlags" {
		flags, err := atoms(args[3], "GFlags")
		if err != nil {
			return f, err
		}
		plain, alpha := len(flags) > 0 && flags[0] == "GFontFeature", false
		for i, flag := range flags {
			if i == 0 {
				continue
			}
			switch flag {
			case "GFC_FONT_ALPHA":
				alpha = true
			case "GFC_FONT_BOLD":
				f.Bold = true
			case "GFC_FONT_ITALIC":
				f.Italic = true
			default:
				plain = false
			}
		}

		if len(args) >= 5 {
			effect, err := integer(args[4])
			if err != nil {
				return f, fmt.Errorf("%s font effect: %w", key, err)
			}
			plain = plain && effect == 0
		}
		if len(args) == 6 {
			padding := args[5]
			if padding.kind == call && padding.name == "GRectMargin" && len(padding.args) == 1 {
				if size, err := integer(padding.args[0]); err != nil || size < 0 {
					return f, fmt.Errorf("%s invalid font margin", key)
				}
			} else if _, err := margin(padding); err != nil {
				return f, fmt.Errorf("%s font margin: %w", key, err)
			}
		}
		f.Alpha = len(args) <= 6 && plain && alpha
	}
	return f, nil
}

func (s Style) NumericFont(role int, suffix string) (FontFace, error) {
	var style, fallback string
	switch suffix {
	case "":
		style, fallback = "Normal", "Normal"
	case "b":
		style, fallback = "Bold", "Normal"
	case "i":
		style, fallback = "Italic", "Italic"
	case "bi":
		style, fallback = "BoldItalic", "Italic"
	default:
		return FontFace{}, fmt.Errorf("invalid GFC font style %q", suffix)
	}
	key := fmt.Sprintf("SF_CtrlTheme_Civ4_Control_Font_Size%d_%s", role, style)
	if _, ok, err := s.registry.find("", key); err != nil {
		return FontFace{}, err
	} else if !ok {
		key = "SF_CtrlTheme_Civ4_Control_Font_Size2_" + fallback
	}
	return s.registry.fontFace("", key)
}
