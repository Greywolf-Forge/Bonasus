//go:build libgodot && linux && amd64 && cgo

package window

import (
	"runtime/cgo"
	"unicode/utf16"
)

type ChoiceEdit struct {
	ReadOnly        bool
	Label, Value    string
	Check, MaxUTF16 int
	Commit          func(string) string
}

func (s *scene) bindChoiceEdit(field nodeRef, edit *ChoiceEdit, checks []bool, bindings *[]cgo.Handle) (refresh, finish func()) {
	s.set(field, "set_max_length", edit.MaxUTF16)
	s.set(field, "set_text", edit.Value)
	if edit.ReadOnly {
		s.set(field, "set_editable", false)
		return nil, nil
	}
	raw := edit.Value
	bind := func(signal string, arg bool, fn func(string)) {
		if !s.checkNativeGuard() {
			return
		}
		s.retainSignalEmitter(field)
		if s.err != nil {
			return
		}
		h := cgo.NewHandle(func(text string) {
			if s.checkNativeGuard() {
				fn(text)
			}
		})
		*bindings = append(*bindings, h)
		s.listenText(field, signal, arg, h)
	}
	bind("text_changed", true, func(text string) {
		units := 0
		for _, r := range text {
			units += utf16.RuneLen(r)
		}
		if edit.MaxUTF16 > 0 && units > edit.MaxUTF16 {
			s.set(field, "set_text", raw)
			return
		}
		raw = text
	})
	finish = func() {
		raw = s.text(field)
		if raw == edit.Value {
			return
		}
		raw = edit.Commit(raw)
		edit.Value = raw
		s.set(field, "set_text", raw)
	}
	bind("text_submitted", true, func(string) { finish() })
	bind("focus_exited", false, func(string) { finish() })
	refresh = func() { s.set(field, "set_editable", checks[edit.Check]) }
	refresh()
	return refresh, finish
}
