package theme

import "fmt"

type VerticalSplitPanel struct {
	Length, Spacing int32
	Divider         Style
	Buttons         [2]Style
	Sizes           [2][2]int32
}

func (m MainStartTheme) VerticalSplit() (v VerticalSplitPanel, err error) {
	s, err := m.Panel.registry.Lookup("GFC_Control_StandardSplitPanel_Style")
	if err != nil {
		return v, err
	}
	if s == nil {
		return v, fmt.Errorf("missing StandardSplitPanel")
	}
	const prefix = "GFC_Control_SplitPanel_"
	for _, p := range []struct {
		name string
		out  *int32
	}{{"VSplitLength", &v.Length}, {"VDividerButtonSpace", &v.Spacing}} {
		value, err := s.registry.resolve(s.Name, prefix+"Size_"+p.name)
		if err != nil {
			return v, err
		}
		n, err := integer(value)
		if err != nil || n < 0 || int64(n) > 2147483647 {
			return v, fmt.Errorf("invalid split size %s", p.name)
		}
		*p.out = int32(n)
	}
	if v.Length == 0 {
		return v, fmt.Errorf("vertical split divider is empty")
	}
	v.Divider, err = s.reference(prefix + "StyleId_VDivider")
	if err != nil {
		return v, err
	}
	for i, side := range []string{"Up", "Down"} {
		v.Buttons[i], err = s.reference(prefix + "StyleId_OneTouch" + side)
		if err != nil {
			return v, err
		}
		v.Sizes[i], err = v.Buttons[i].buttonDefault()
		if err != nil {
			return v, err
		}
	}
	return v, nil
}
