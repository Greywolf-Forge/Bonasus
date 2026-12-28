package theme

import (
	"fmt"
	"math"
)

func (s Style) ScrollPanelBarExtent() ([2]int, error) {
	var out [2]int
	if s.registry == nil {
		return out, fmt.Errorf("scroll panel has no theme")
	}
	p, e := s.registry.Lookup("GFC_Control_StandardScrollPanel_Style")
	if e != nil {
		return out, e
	}
	if p == nil {
		return out, fmt.Errorf("missing standard scroll panel")
	}
	frame, e := p.reference("GFC_Control_ScrollPanel_StyleId_ScrollFrame")
	if e != nil {
		return out, e
	}
	table, e := frame.reference("GFC_Control_ScrollFrame_StyleId_Table")
	if e != nil {
		return out, e
	}
	v, e := s.registry.resolve(table.Name, "GFC_Control_Table_Size_Scroll")
	if e != nil {
		return out, e
	}
	xy, e := vector(v, "GSize", 2)
	if e != nil {
		return out, e
	}
	for i := range out {
		out[i], e = integer(xy[i])
		if e != nil || out[i] < 0 || out[i] > math.MaxInt32 {
			return out, fmt.Errorf("invalid source scrollbar extent")
		}
	}
	return out, nil
}
