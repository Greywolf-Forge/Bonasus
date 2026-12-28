package theme

import (
	"fmt"
	"math"
)

type ScrollMiddle struct {
	Style, GripStyle                Style
	GripTrackedPress                bool
	Minimum                         int32
	Inset                           [2]int32
	First, Repeat, RepeatAfterFirst uint32
}

func (s Style) scrollMiddle(vertical bool) (m ScrollMiddle, err error) {
	axis := "H"
	if vertical {
		axis = "V"
	}
	m.Style = s
	m.GripStyle, err = s.reference("GFC_Control_Scroll_StyleId_" + axis + "Grip")
	if err != nil {
		return
	}
	flag, e := m.GripStyle.buttonFlag("TrackedPress")
	if e != nil {
		return m, e
	}
	switch flag {
	case "GFC_CF_BUTTON_TRACKEDPRESS":
		m.GripTrackedPress = true
	case "GFC_CF_BUTTON_TRACKEDPRESS_OFF":
	default:
		return m, fmt.Errorf("Scroll grip needs an explicit TrackedPress selector")
	}
	raw, e := s.registry.resolve(s.Name, "GFC_Control_Scroll_Size_"+axis+"GripMinLength")
	if e != nil {
		return m, e
	}
	n, e := integer(raw)
	if e != nil || n <= 0 || n > math.MaxInt32 {
		return m, fmt.Errorf("invalid Scroll minimum grip")
	}
	m.Minimum = int32(n)
	raw, e = s.registry.resolve(s.Name, "GFC_Control_Scroll_Size_"+axis+"GripInset")
	if e != nil {
		return m, e
	}
	v, e := vector(raw, "GRangeMargin", 2)
	if e != nil {
		return m, e
	}
	for i, token := range v {
		n, e := integer(token)
		if e != nil || n < math.MinInt32 || n > math.MaxInt32 {
			return m, fmt.Errorf("invalid Scroll grip inset")
		}
		m.Inset[i] = int32(n)
	}
	m.First, err = s.scrollTrackDelay("First", 0)
	if err != nil {
		return
	}
	m.Repeat, err = s.scrollTrackDelay("Repeat", 0)
	if err != nil {
		return
	}
	m.RepeatAfterFirst, err = s.scrollTrackDelay("Repeat", 90)
	return
}

func (s Style) scrollTrackDelay(which string, absent uint32) (uint32, error) {
	if s.registry == nil {
		return 0, fmt.Errorf("Scroll track delay requires mounted theme")
	}
	key := "GFC_Control_Scroll_Delay_TrackStepping_" + which
	_, found, err := s.registry.find(s.Name, key)
	if err != nil {
		return 0, err
	}
	if !found {
		return absent, nil
	}
	raw, err := s.registry.resolve(s.Name, key)
	if err != nil {
		return 0, err
	}
	n, err := integer(raw)
	if err != nil || n < 0 || uint64(n) > math.MaxUint32 {
		return 0, fmt.Errorf("invalid Scroll track %s delay u32", which)
	}
	return uint32(n), nil
}
