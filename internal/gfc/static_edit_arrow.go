package gfc

func StaticEditArrowStep(offset, client, content [2]int32, axis int, forward bool) ([2]int32, error) {
	return staticEditBarCommand(offset, client, content, axis, 1, 5, forward)
}

func (i Input) StaticEditCurrent(frame *Frame) bool {
	if i.Link != nil || i.Cell != nil || i.Alternate {
		return false
	}
	old, now, a, b, err := frame.screenInputPair(i)
	return err == nil && a.Kind == "MultilineText" && b.Kind == a.Kind &&
		a.Text == b.Text && sameWidgetBranch(old, now, a, b, false)
}
