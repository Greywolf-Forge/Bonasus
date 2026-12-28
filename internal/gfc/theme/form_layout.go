package theme

import (
	"fmt"
	"math"
)

type FormFlowMetrics struct {
	Body, ScrollPanel Style
	Minimum           [2]int
	Parent            [4]int
	Gap, ScrollWidth  int
}

func (m FormFlowMetrics) PopupWindowSize(size [2]int32, surface *WindowSurface) ([2]int, error) {
	var frame [2]int
	for i, requested := range size {
		n := int64(max(requested, 0)) + int64(surface.Border[i]) + int64(surface.Border[i+2])
		if n > math.MaxInt32 || n < 0 {
			return [2]int{}, fmt.Errorf("popup box %v exceeds native window dimensions", size)
		}
		frame[i] = max(m.Minimum[i], int(n))
	}
	return frame, nil
}

func (s Style) FormFlowMetrics() (m FormFlowMetrics, err error) {
	lookup := func(name string) (Style, error) {
		st, e := s.registry.Lookup(name)
		if e != nil {
			return Style{}, e
		}
		if st == nil {
			return Style{}, fmt.Errorf("missing control style %s", name)
		}
		return *st, nil
	}
	metric := func(st Style, key string) (int, error) {
		raw, e := st.registry.resolve(st.Name, key)
		if e != nil {
			return 0, e
		}
		n, e := integer(raw)
		if e != nil || n < 0 || n > math.MaxInt32 {
			return 0, fmt.Errorf("invalid size %s on %s", key, st.Name)
		}
		return n, nil
	}
	parent, e := lookup("GFC_Control_StandardPanel_Style")
	if e != nil {
		return m, e
	}
	m.Parent, e = parent.PanelClientInsets(-1)
	if e != nil {
		return m, e
	}
	m.Body, e = lookup("GFC_Control_StandardLabel_Style")
	if e != nil {
		return m, e
	}
	v, e := s.registry.resolve(s.Name, "GFC_Control_Window_Size_DefaultMin_Normal")
	if e != nil {
		return m, e
	}
	a, e := vector(v, "GSize", 2)
	if e != nil {
		return m, e
	}
	for i := range m.Minimum {
		m.Minimum[i], e = integer(a[i])
		if e != nil || m.Minimum[i] < 0 || m.Minimum[i] > math.MaxInt32 {
			return m, fmt.Errorf("invalid window minimum %s", s.Name)
		}
	}
	m.Gap, e = metric(s, "GFC_Control_BoxLayout_Size_VSpacing")
	if e != nil {
		return m, e
	}
	panel, e := lookup("GFC_Control_StandardScrollPanel_Style")
	if e != nil {
		return m, e
	}
	m.ScrollPanel = panel
	frame, e := panel.reference("GFC_Control_ScrollPanel_StyleId_ScrollFrame")
	if e != nil {
		return m, e
	}
	table, e := frame.reference("GFC_Control_ScrollFrame_StyleId_Table")
	if e != nil {
		return m, e
	}
	scroll, e := table.reference("GFC_Control_Table_StyleId_VScroll")
	if e != nil {
		return m, e
	}
	m.ScrollWidth, e = metric(scroll, "GFC_Control_Scroll_Size_VDefault")
	if e != nil {
		return m, e
	}
	for _, part := range []string{"UpButton", "DownButton"} {
		btn, e := scroll.reference("GFC_Control_Scroll_StyleId_" + part)
		if e != nil {
			return m, e
		}
		size, e := btn.buttonDefault()
		if e != nil {
			return m, e
		}
		m.ScrollWidth = max(m.ScrollWidth, int(size[0]))
	}
	return m, nil
}

func (s Style) ButtonItemSpace() (int, error) {
	v, e := s.registry.resolve(s.Name, "GFC_Control_Button_Size_ItemSpace")
	if e != nil {
		return 0, e
	}
	n, e := integer(v)
	if e != nil || n < 0 || n > math.MaxInt32 {
		return 0, fmt.Errorf("invalid button item spacing on %s", s.Name)
	}
	return n, nil
}

func (s Style) FormButtonSize() (FontFace, [2]int32, error) {
	face, e := s.registry.fontFace(s.Name, "GFC_Control_Button_Font_Text")
	if e != nil {
		return FontFace{}, [2]int32{}, e
	}
	size, e := s.buttonDefault()
	return face, size, e
}
