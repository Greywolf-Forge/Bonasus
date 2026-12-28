package gfc

import "math"

type ScreenEdit struct {
	Maximum, DataSize, StyleMaximum int
	Preferred                       int32
	Source                          *ControlSource

	Replacement uint64
	generation  uint64
}

func (w *ScreenWidget) detachEdit() {
	if w.Edit != nil {
		edit := *w.Edit
		w.Edit = &edit
	}
}

func (e ScreenEdit) InputLimit() int {
	maximum := e.Maximum
	if maximum == 0 {
		maximum = e.StyleMaximum
	}
	if e.DataSize > 0 && (maximum <= 0 || e.DataSize < maximum) {
		return e.DataSize
	}
	if maximum <= 0 {
		return math.MaxInt
	}
	return maximum
}

func (e ScreenEdit) acceptReplacement(old, next string) bool {
	if next == "" {
		return true
	}
	size := EditUnits(next)
	return size <= e.InputLimit() && (e.DataSize <= 0 || EditUnits(old)+size <= e.DataSize)
}

func (o *Owner) EditText(handle uint64, args []any) (string, error) {
	var text string
	_, err := o.screenCall(handle, "getEditBoxString", args, &text, nil)
	return text, err
}

func (i Input) IsScreenEdit() bool {
	if i.ControlSource == nil || !i.IsScreen() {
		return false
	}
	widgets := i.Frame.screens[i.Dialog].Widgets
	return i.Control >= 0 && i.Control < len(widgets) && widgets[i.Control].Edit != nil
}

func (o *Owner) acceptScreenEdit(in Input) error {
	old, now, a, b, err := o.view.Load().screenInputPair(in)
	if err != nil {
		return err
	}
	if b.Edit == nil || a.Edit.generation != b.Edit.generation || !sameWidgetBranch(old, now, a, b, false) {
		return ErrRetiredScreenInput
	}
	s, staged := o.findScreen(in.Dialog)
	if s == nil || !s.Active || s.activation != now.activation {
		return ErrRetiredScreenInput
	}
	index := s.inputSlot(in.Control, a)
	if index < 0 {
		return ErrRetiredScreenInput
	}
	live := s.Widgets[index]
	if live.Edit == nil || live.Edit.generation != b.Edit.generation || !sameWidgetBranch(now, s, b, live, false) || EditUnits(in.Text) > live.Edit.InputLimit() {
		return ErrRetiredScreenInput
	}
	if in.Text == s.Widgets[index].Text {
		return nil
	}
	s = o.writableScreen(in.Dialog, s, staged)
	field := &s.Widgets[index]
	edit := *field.Edit
	edit.Source = in.ControlSource
	field.Text, field.Edit = in.Text, &edit
	o.repaint(in.Dialog, index)
	return nil
}
