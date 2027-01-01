package theme

import (
	"errors"
	"fmt"
	"math"
)

type SliderMetrics struct {
	Default, Grip, GripOffset                                          [2]int
	Margin, GripInset, TrackMargin, TrackGripMargin, TrackBorderMargin [4]int
	Thickness                                                          int
}

func (s Style) SliderMetrics(vertical bool) (m SliderMetrics, grip Style, err error) {
	if s.registry == nil {
		return m, grip, errors.New("slider has no active theme")
	}
	axis := "H"
	if vertical {
		axis = "V"
	}
	read := func(suffix string) (value, error) {
		return s.registry.resolve(s.Name, "GFC_Control_Slider_Size_"+axis+suffix)
	}
	for _, field := range []struct {
		name, kind string
		out        *[2]int
	}{
		{"Default", "GSize", &m.Default}, {"Grip", "GSize", &m.Grip}, {"GripOffset", "GPoint", &m.GripOffset},
	} {
		v, e := read(field.name)
		if e != nil {
			return m, grip, e
		}
		args, e := vector(v, field.kind, 2)
		if e != nil {
			return m, grip, e
		}
		for n := range args {
			x, e := integer(args[n])
			if e != nil || x < math.MinInt32 || x > math.MaxInt32 || field.kind == "GSize" && x < 0 {
				return m, grip, fmt.Errorf("invalid %s%s", axis, field.name)
			}
			field.out[n] = x
		}
	}
	for _, field := range []struct {
		name   string
		out    *[4]int
		signed bool
	}{
		{"Margin", &m.Margin, false}, {"GripInset", &m.GripInset, false}, {"TrackMargin", &m.TrackMargin, false},
		{"TrackGripMargin", &m.TrackGripMargin, false}, {"TrackBorderMargin", &m.TrackBorderMargin, true},
	} {
		v, e := read(field.name)
		if e != nil {
			return m, grip, e
		}
		*field.out, e = rectMargin(v)
		if e != nil {
			return m, grip, e
		}
		for _, n := range *field.out {
			if n < math.MinInt32 || n > math.MaxInt32 || n < 0 && !field.signed {
				return m, grip, fmt.Errorf("invalid %s%s", axis, field.name)
			}
		}
	}
	v, e := read("TrackThickness")
	if e != nil {
		return m, grip, e
	}
	m.Thickness, e = integer(v)
	if e != nil || m.Thickness < 0 || m.Thickness > math.MaxInt32 {
		return m, grip, errors.New("invalid slider thickness")
	}
	ref, e := s.registry.resolve(s.Name, "GFC_Control_Slider_StyleId_"+axis+"Grip")
	if e != nil {
		return m, grip, e
	}
	name, e := atoms(ref, "GPropertyId")
	if e != nil || len(name) != 1 {
		return m, grip, errors.New("invalid slider grip style")
	}
	style, e := s.registry.Lookup(name[0])
	if e != nil {
		return m, grip, e
	}
	if style == nil {
		return m, grip, fmt.Errorf("missing slider grip style %s", name[0])
	}
	return m, *style, nil
}

func (m SliderMetrics) TrackOrigin(vertical bool) int {
	axis := 0
	if vertical {
		axis = 1
	}
	logical := max(0, m.Grip[axis]-m.GripInset[axis]-m.GripInset[axis+2])
	return m.Margin[axis] + m.TrackMargin[axis] + m.GripInset[axis] + logical/2 - m.TrackGripMargin[axis]
}

func (m SliderMetrics) ExplicitFootprint(vertical bool, length int32) (int, int) {
	a, b := 0, 1
	if vertical {
		a, b = 1, 0
	}
	axis := max(1, max(1, int(length))-m.TrackGripMargin[a]-m.TrackGripMargin[a+2]) + m.Grip[a] + m.Margin[a] + m.Margin[a+2]
	cross := max(m.Grip[b], m.Thickness) + m.Margin[b] + m.Margin[b+2]
	if vertical {
		return cross, axis
	}
	return axis, cross
}
