package gfc

import "errors"

func (o *Owner) NonMainScreenPointerBlocked() (bool, error) {
	if o == nil {
		return false, errors.New("screen pointer query requires a GFC owner")
	}
	group := o.highestScreenGroup()
	for pos := 0; pos < len(o.screenOrder); pos++ {
		screen, _ := o.findScreen(o.screenOrder[pos])
		if screen == nil || screen.mainSlot || !screen.Active || screen.Group != group {
			continue
		}
		if screen.Ship == nil && !screen.spaceShipKnownNull {
			return false, errors.New("screen pointer query requires a screen and a camera handler")
		}

	}
	return false, nil
}
