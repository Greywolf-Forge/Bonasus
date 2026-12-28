package theme

import (
	"fmt"
	"math"
	"strings"
)

func (s Style) AttachmentBox(image bool) (inset [4]int, floor, offset [2]int, err error) {
	if s.registry == nil {
		return
	}
	prefix := "GFC_Control_Label_Size_"
	key := "Margin"
	if image {
		prefix = "GFC_Control_Button_Size_"
		key = "BorderMargin"
	}
	v, err := s.registry.resolve(s.Name, prefix+key)
	if err != nil {
		return
	}
	inset, err = margin(v)
	if err != nil {
		return
	}
	key, kind := "TextOffset", "GPoint"
	out := &offset
	if image {
		key, kind, out = "Default", "GSize", &floor
	}
	v, err = s.registry.resolve(s.Name, prefix+key)
	if err != nil {
		return
	}
	a, e := vector(v, kind, 2)
	if e != nil {
		err = e
		return
	}
	for i := range a {
		n, e := integer(a[i])
		if e != nil || n > math.MaxInt32 || n < math.MinInt32 || image && n < 0 {
			err = fmt.Errorf("invalid attached control %s", key)
			return
		}
		(*out)[i] = n
	}
	return
}

func (s Style) LabelDefaultSize() (size [2]int, err error) {
	v, err := s.registry.resolve(s.Name, "GFC_Control_Label_Size_Default")
	if err != nil {
		return size, err
	}
	a, err := vector(v, "GSize", 2)
	if err != nil {
		return size, err
	}
	for i, part := range a {
		size[i], err = integer(part)
		if err != nil || size[i] < 0 || size[i] > math.MaxInt32 {
			return size, fmt.Errorf("invalid default label size in %s", s.Name)
		}
	}
	return size, nil
}

func (s Style) LabelAlignment(overrides ...string) (align [2]float64, err error) {
	names := [2][3]string{{"LEFT", "HCENTER", "RIGHT"}, {"TOP", "VCENTER", "BOTTOM"}}
	for axis, key := range []string{"HAlign", "VAlign"} {
		v, err := s.registry.resolve(s.Name, "GFC_Control_Label_Flag_"+key)
		if err != nil {
			return align, err
		}
		flags, err := atoms(v, "GFlags")
		if err != nil || len(flags) != 2 || flags[0] != "GLabelCtrl" {
			return align, fmt.Errorf("invalid label %s on %s", key, s.Name)
		}
		ok := false
		for i, name := range names[axis] {
			if flags[1] == "GFC_CF_LABEL_"+name {
				align[axis] = float64(i) / 2
				ok = true
				break
			}
		}
		if !ok {
			return align, fmt.Errorf("unresolved label %s %s", key, flags[1])
		}

		for _, flag := range overrides {
			for i, name := range names[axis] {
				if strings.TrimPrefix(flag, "GFC_") == "CF_LABEL_"+name {
					align[axis] = float64(i) / 2
				}
			}
		}
	}
	return align, nil
}
