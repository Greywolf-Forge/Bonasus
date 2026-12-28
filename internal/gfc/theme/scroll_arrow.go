package theme

import (
	"fmt"
	"math"
)

type ScrollArrow struct {
	Style         Style
	Preferred     [2]int32
	First, Repeat uint32
}

func (s Style) scrollArrows(vertical bool) (out [2]ScrollArrow, err error) {
	names := [2]string{"LeftButton", "RightButton"}
	if vertical {
		names = [2]string{"UpButton", "DownButton"}
	}
	for i, name := range names {
		a := &out[i]
		a.Style, err = s.reference("GFC_Control_Scroll_StyleId_" + name)
		if err != nil {
			return out, err
		}
		a.Preferred, _, err = a.Style.emptyButtonQueries()
		if err != nil {
			return out, err
		}
		a.First, err = a.Style.buttonHoldDelay("First", 250)
		if err != nil {
			return out, err
		}
		a.Repeat, err = a.Style.buttonHoldDelay("Repeat", 90)
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

func (s Style) buttonHoldDelay(which string, absent uint32) (uint32, error) {
	if s.registry == nil {
		return 0, fmt.Errorf("Scroll arrow delay requires the mounted theme")
	}
	key := "GFC_Control_Button_Delay_HoldTimer_" + which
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
		return 0, fmt.Errorf("invalid Scroll arrow %s delay u32", which)
	}
	return uint32(n), nil
}
