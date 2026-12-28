package gfc

func (i Input) AlternateButton() (Input, bool) {
	if !i.IsScreen() || i.Link != nil {
		return Input{}, false
	}
	i.Alternate = true
	event, err := i.Frame.resolveScreenTarget(i, false)
	return i, err == nil && event.Alternate
}

func (press Input) SameButton(hit Input) bool {
	if press.Frame == nil || !press.Frame.SameOwner(hit.Frame) || press.Dialog != hit.Dialog {
		return false
	}
	if press.IsScreen() {
		if !hit.IsScreen() || (press.Cell == nil) != (hit.Cell == nil) || press.Cell != nil && *press.Cell != *hit.Cell {
			return false
		}
		_, a, b := press.HoverIdentity()
		_, c, d := hit.HoverIdentity()
		if a != c || b != d {
			return false
		}
		_, err := hit.Frame.resolveScreenTarget(press, false)
		return err == nil
	}
	if press.Control != hit.Control {
		return false
	}
	_, _, err := press.tabTarget(hit.Frame, hit.Frame.dialogs[hit.Dialog])
	return err == nil
}

func (i Input) ScreenHitTestable() bool {
	if i.Frame == nil {
		return false
	}
	old, now, a, b, err := i.Frame.screenInputPair(i)
	return err == nil && sameWidgetBranch(old, now, a, b, true)
}
