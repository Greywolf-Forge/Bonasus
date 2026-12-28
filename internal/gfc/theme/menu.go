package theme

import (
	"errors"
	"fmt"
	"math"
)

type MenuMetrics struct {
	Font, SelectedFont                                                                                 FontFace
	Minimum                                                                                            [2]int
	Margin, TextMargin, Border, Extent                                                                 [4]int
	ImageColumn, ImageSpace, TextSpace, TextMinimum, ArrowColumn, ArrowSpace, DropDownDelay, HideDelay int
	Text, SelectedText                                                                                 [4]uint8
	BorderStyle                                                                                        Style
}

func (s Style) MenuMetrics() (m MenuMetrics, err error) {
	if s.registry == nil {
		return m, errors.New("menu requires an active theme")
	}
	resolve := func(key string) (value, error) { return s.registry.resolve(s.Name, "GFC_Control_Menu_"+key) }
	read := func(v value, n *int) error {
		var e error
		*n, e = integer(v)
		if e != nil {
			return e
		}
		if *n < 0 || *n > math.MaxInt32 {
			return fmt.Errorf("menu metric outside GFC coordinates: %d", *n)
		}
		return nil
	}
	for name, where := range map[string]*int{"Size_ImageColumn": &m.ImageColumn, "Size_ImageSpace": &m.ImageSpace, "Size_TextSpace": &m.TextSpace, "Size_TextMinimum": &m.TextMinimum, "Size_ArrowColumn": &m.ArrowColumn, "Size_ArrowSpace": &m.ArrowSpace, "Delay_DropDown": &m.DropDownDelay, "Delay_HideMenu": &m.HideDelay} {
		v, e := resolve(name)
		if e != nil {
			return m, e
		}
		if e = read(v, where); e != nil {
			return m, e
		}
	}
	for key, where := range map[string]*[4]int{"Size_Margin": &m.Margin, "Size_TextMargin": &m.TextMargin, "Size_ExtentMargin": &m.Extent} {
		v, e := resolve(key)
		if e != nil {
			return m, e
		}
		*where, e = margin(v)
		if e != nil {
			return m, e
		}
	}
	v, e := resolve("Size_Minimum")
	if e != nil {
		return m, e
	}
	xy, e := vector(v, "GSize", 2)
	if e != nil {
		return m, e
	}
	for i := range xy {
		if e = read(xy[i], &m.Minimum[i]); e != nil {
			return m, e
		}
	}
	v, e = resolve("StyleId_Border")
	if e != nil {
		return m, e
	}
	names, e := atoms(v, "GPropertyId")
	if e != nil || len(names) != 1 {
		return m, errors.New("invalid authored menu border")
	}
	border, e := s.registry.Lookup(names[0])
	if e != nil || border == nil {
		return m, fmt.Errorf("missing GFC menu border %s", names[0])
	}
	m.BorderStyle = *border
	v, e = s.registry.resolve(names[0], "GFC_Control_Border_Size_Margin")
	if e != nil {
		return m, e
	}
	m.Border, e = margin(v)
	if e != nil {
		return m, e
	}
	m.Text, e = s.Color("GFC_Control_Menu_Color_Text_Default")
	if e != nil {
		return m, e
	}
	m.SelectedText, e = s.Color("GFC_Control_Menu_Color_Text_Select")
	if e != nil {
		return m, e
	}
	m.Font, m.SelectedFont, e = s.menuFonts()
	return m, e
}

func (s Style) menuFonts() (normal, selected FontFace, err error) {
	normal, err = s.registry.fontFace(s.Name, "GFC_Control_Menu_Font_Default")
	if err == nil {
		selected, err = s.registry.fontFace(s.Name, "GFC_Control_Menu_Font_Select")
	}
	return
}

func (s Style) MenuArrow(state string) ([]PanelLayer, error) {
	slots, e := s.registry.layerSlots(property{s.Name, "GFC_CtrlTheme_Bitmap_Control_Menu_Skin_Arrow_" + state}, map[property]bool{})
	if e != nil {
		return nil, e
	}
	var layers []PanelLayer
	for _, slot := range slots {
		if len(slot.fields) == 0 {
			continue
		}
		if center, ok := slot.fields["Center"]; ok {
			if _, duplicate := slot.fields["Image"]; duplicate {
				return nil, fmt.Errorf("%s: competing menu arrow textures", s.Name)
			}
			slot.fields["Image"] = center
			delete(slot.fields, "Center")
		}
		layer, e := s.registry.panelLayer(s.Name, slot)
		if e != nil {
			return nil, e
		}
		layers = append(layers, layer)
	}
	return layers, nil
}
