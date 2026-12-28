package theme

import (
	"errors"
	"fmt"
	"math"
)

type TableMetrics struct {
	HGrid, VGrid                       bool
	RowHeight, HeaderHeight, ItemSpace int
	Content, Text, Border              [4]int
}

func (s Style) TableCellFont(selected bool) (FontFace, error) {
	if s.registry == nil {
		return FontFace{}, errors.New("table has no active theme")
	}
	key := "GFC_Control_Table_Font_Text_Default"
	if selected {
		key = "GFC_Control_Table_Font_Text_Select"
	}
	raw, ok, err := s.registry.find(s.Name, key)
	if err != nil || !ok {
		return FontFace{}, err
	}
	v, err := s.registry.evaluate(s.Name, raw)
	if err != nil {
		return FontFace{}, err
	}
	if v.kind == numberValue && v.name == "0" {
		return FontFace{}, nil
	}
	return decodeFontFace(key, v)
}

func (s Style) TableMetrics() (m TableMetrics, err error) {
	if s.registry == nil {
		return m, errors.New("table has no active theme")
	}
	get := func(key string) (value, error) { return s.registry.resolve(s.Name, "GFC_Control_Table_"+key) }
	for name, out := range map[string]*int{"Size_CellHeight": &m.RowHeight, "Size_CellItemSpace": &m.ItemSpace} {
		v, e := get(name)
		if e != nil {
			return m, e
		}
		*out, e = integer(v)
		if e != nil {
			return m, e
		}
		if *out < 0 || *out > math.MaxInt32 {
			return m, fmt.Errorf("invalid %s", name)
		}
	}
	if m.RowHeight == 0 {
		return m, errors.New("zero authored table row height")
	}
	header, e := get("Size_Header")
	if e != nil {
		return m, e
	}
	xy, e := vector(header, "GSize", 2)
	if e != nil {
		return m, e
	}
	m.HeaderHeight, e = integer(xy[1])
	if e != nil {
		return m, e
	}
	if m.HeaderHeight < 0 || m.HeaderHeight > math.MaxInt32 {
		return m, errors.New("invalid table header height")
	}
	for name, out := range map[string]*[4]int{"Size_CellContentMargin": &m.Content, "Size_CellTextMargin": &m.Text} {
		v, e := get(name)
		if e != nil {
			return m, e
		}
		*out, e = margin(v)
		if e != nil {
			return m, e
		}
		for _, n := range *out {
			if n > math.MaxInt32 {
				return m, fmt.Errorf("invalid %s", name)
			}
		}
	}
	for _, grid := range []struct {
		name, bit string
		dst       *bool
	}{
		{"HGrid", "GFC_CF_TABLE_DRAW_HGRID", &m.HGrid}, {"VGrid", "GFC_CF_TABLE_DRAW_VGRID", &m.VGrid}} {
		v, e := get("Flag_" + grid.name)
		if e != nil {
			return m, e
		}
		if v.kind == numberValue && v.name == "0" {
			continue
		}
		bits, e := atoms(v, "GFlags")
		if e != nil || len(bits) != 2 || bits[1] != grid.bit {
			return m, fmt.Errorf("invalid table grid flag %s", grid.name)
		}
		*grid.dst = true
	}
	borders, err := s.TableBorders()
	if err != nil {
		return m, err
	}
	for _, border := range borders {
		for _, in := range [][4]int{border.Margin, border.Extra} {
			for i, n := range in {
				if n > math.MaxInt32-m.Border[i] {
					return m, errors.New("table border exceeds coordinate range")
				}
				m.Border[i] += n
			}
		}
	}
	return m, nil
}

func (s Style) TableBorders() (m [2]PanelTitleGeometry, err error) {
	if s.registry == nil {
		return m, errors.New("table has no active theme")
	}
	get := func(key string) (value, error) { return s.registry.resolve(s.Name, "GFC_Control_Table_"+key) }
	for index, border := range []struct{ flag, role, bit string }{{"NoBorder", "OuterBorder", "GFC_CF_TABLE_NOBORDER"}, {"NoInnerBorder", "InnerBorder", "GFC_CF_TABLE_NOINNERBORDER"}} {
		v, e := get("Flag_" + border.flag)
		if e != nil {
			return m, e
		}
		if !(v.kind == numberValue && v.name == "0") {
			bits, e := atoms(v, "GFlags")
			if e != nil || len(bits) != 2 || bits[1] != border.bit {
				return m, fmt.Errorf("unknown table border flag %s", border.flag)
			}
			continue
		}
		style, e := s.reference("GFC_Control_Table_StyleId_" + border.role)
		if e != nil {
			return m, e
		}
		g := &m[index]
		g.Border = style
		renderer, ok, e := style.registry.find(style.Name, "GFC_Control_Renderer_Control")
		if e != nil {
			return m, e
		}
		if !ok {
			return m, fmt.Errorf("%s has no border renderer", style.Name)
		}
		g.EmptyBorder = renderer.name == "GFC_CtrlTheme_Bitmap_Control_Border_Renderer_ControlEmpty"
		for _, field := range []struct {
			name string
			out  *[4]int
		}{{"Margin", &g.Margin}, {"ExtraMargin", &g.Extra}} {
			raw, e := style.registry.resolve(style.Name, "GFC_Control_Border_Size_"+field.name)
			if e != nil {
				return m, e
			}
			*field.out, e = margin(raw)
			if e != nil {
				return m, e
			}
		}
	}
	return m, nil
}

func (s Style) TableHeaderButton(sorted, ascending bool) (Style, error) {
	if s.registry == nil {
		return Style{}, errors.New("table header has no active theme")
	}
	header, err := s.reference("GFC_Control_Table_StyleId_HHeader")
	if err != nil {
		return Style{}, err
	}
	const prefix = "GFC_Control_Header_StyleId_"
	if sorted {
		role := "HSortDescendButton"
		if ascending {
			role = "HSortAscendButton"
		}
		if _, ok, err := header.registry.find(header.Name, prefix+role); err != nil {
			return Style{}, err
		} else if ok {
			return header.reference(prefix + role)
		}
	}
	if _, ok, err := header.registry.find(header.Name, prefix+"HButton"); err != nil {
		return Style{}, err
	} else if ok {
		return header.reference(prefix + "HButton")
	}
	style, err := header.registry.Lookup("GFC_Control_StandardButton_Style")
	if err != nil {
		return Style{}, err
	}
	if style == nil {
		return Style{}, errors.New("table header has no registered standard button")
	}
	return *style, nil
}
