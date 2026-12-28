//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "texture.h"
#include "pointer.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"runtime/cgo"
	"unsafe"

	"bonasusx5/internal/gfc"
)

type formFocus struct {
	frame              *gfc.Frame
	handle             uint64
	kind, label        string
	group, index       int32
	caret, first, last int
	selected           bool
}

func (t *DialogTree) focusedFormControl(s *scene) *formFocus {
	if t == nil {
		return nil
	}
	for _, c := range t.formControls {
		v := c.descriptor
		if v.Kind == "Expand" || s.integer(c.node, "has_focus") == 0 {
			continue
		}
		f := &formFocus{frame: t.frame, handle: c.handle, kind: v.Kind, label: v.Label, group: v.Group, index: v.Index}
		if v.Kind == "Edit" || v.Kind == "SpinEdit" {
			f.caret = s.integer(c.node, "get_caret_column")
			f.selected = s.integer(c.node, "has_selection") != 0
			if f.selected {
				f.first = s.integer(c.node, "get_selection_from_column")
				f.last = s.integer(c.node, "get_selection_to_column")
			}
		}
		return f
	}
	return nil
}

func (t *DialogTree) frontPopup() *gfc.PopupForm {
	for i := len(t.report.Forms) - 1; i >= 0; i-- {
		form := &t.report.Forms[i]
		if form.Minimized {
			continue
		}
		if form.ResolutionDecision {
			break
		}
		return form
	}
	return nil
}

func (t *DialogTree) frontForm() uint64 {
	if form := t.frontPopup(); form != nil {
		return form.Handle()
	}
	return 0
}

func (t *DialogTree) acceptSpinForm() bool {
	if !t.current() || t.signal == 0 || t.inputError != nil {
		return false
	}
	q := t.frontPopup()
	if q == nil || !q.HasAutomaticOK() {
		return false
	}
	s := scene{w: t.window, tree: t}
	focus := t.focusedFormControl(&s)
	if s.err != nil {
		t.inputError = s.err
		return true
	}
	if focus == nil || focus.handle != q.Handle() || !t.current() {
		return false
	}
	switch focus.kind {
	case "SpinBox", "SpinUp", "SpinDown":
		bound := t.signal.Value().(*signalTarget)
		if input, ok := bound.controlInput(focus.handle); ok && t.current() {
			input.Control = 0
			bound.inbox.Post(input)
		}
		return true
	}
	return false
}

func (t *DialogTree) cancelFrontForm() bool {
	if !t.current() || t.signal == 0 || t.inputError != nil {
		return false
	}
	q := t.frontPopup()
	if q == nil || !q.CancelOnEscape {
		return false
	}
	s := scene{w: t.window, tree: t}
	for _, c := range t.formControls {
		if c.handle == q.Handle() && (c.descriptor.Kind == "Edit" || c.descriptor.Kind == "SpinEdit") &&
			s.integer(c.node, "has_focus") != 0 {
			return false
		}
	}
	if s.err != nil || !t.current() {
		t.inputError = s.err
		return true
	}
	bound := t.signal.Value().(*signalTarget)
	bound.inbox.Post(gfc.Input{Frame: bound.frame, Dialog: q.Handle(), Control: -1, CancelForm: true})
	return true
}

func (c formControl) acceptsFocus(s *scene) bool {
	return s.integer(c.node, "is_visible_in_tree") != 0 &&
		s.integer(c.node, "get_focus_mode") != 0 &&
		(c.descriptor.Kind != "Button" || s.integer(c.node, "is_disabled") == 0)
}

func (t *DialogTree) focusTarget(old *formFocus, eligible func(formControl) bool) (formControl, bool) {
	handle := t.frontForm()
	var first formControl
	if handle == 0 {
		return first, false
	}
	for _, c := range t.formControls {
		if c.handle != handle || !eligible(c) {
			continue
		}
		if first.handle == 0 {
			first = c
		}
		v := c.descriptor
		if old != nil && t.frame.SameOwner(old.frame) && old.handle == handle &&
			old.kind == v.Kind && old.group == v.Group && old.index == v.Index && old.label == v.Label {
			return c, true
		}
	}
	return first, false
}

func (t *DialogTree) focusPresentedForm(s *scene, old *formFocus, previous *DialogTree) {
	c, restore := t.focusTarget(old, func(c formControl) bool { return c.acceptsFocus(s) })

	if old != nil && old.kind == "SpinEdit" && !restore && previous != nil && t.frame.SameOwner(old.frame) {
		prior := previous.spins[old.handle][old.index]
		for _, spin := range t.spinControls {
			if spin.handle == old.handle && spin.group == old.index && prior != nil && spin.state.source == prior.source {
				spin.commit(s)
				break
			}
		}
	}
	if c.node == nil {
		return
	}
	s.set(c.node, "grab_focus")
	if restore && (c.descriptor.Kind == "Edit" || c.descriptor.Kind == "SpinEdit") {
		s.set(c.node, "set_caret_column", old.caret)
		if old.selected {
			s.set(c.node, "select", old.first, old.last)
		} else {
			s.set(c.node, "deselect")
		}
	}
}

func (s *scene) listenFormFocus(t *DialogTree, q gfc.PopupForm, node nodeRef, kind string) {
	if q.ResolutionDecision || t.signal == 0 {
		return
	}
	control := formControl{node: node, handle: q.Handle(), descriptor: FormBounds{Kind: kind}}
	h := cgo.NewHandle(func(string) {
		w := t.window
		if !t.current() || w.gui.popup != t || t.frontForm() != control.handle {
			return
		}
		current := scene{w: w, tree: t}
		if control.acceptsFocus(&current) && current.integer(node, "has_focus") == 0 {
			var active C.int
			var failure C.x5_win_error
			if C.x5_button_window_focus(w.native, unsafe.Pointer(node), &active, &failure) == 0 {
				t.inputError = errors.New(C.GoString(&failure.text[0]))
				return
			}
			if active != 0 {
				current.set(node, "grab_focus")
			}
		}
		if current.err != nil {
			t.inputError = current.err
		}
	})
	t.textSignals = append(t.textSignals, h)
	s.listenText(node, "mouse_entered", false, h)
}

func (s *scene) listenFormEditClose(t *DialogTree, edit nodeRef, id uint64, group int32) {
	if s.err != nil {
		return
	}
	h := cgo.NewHandle(func(key int) bool {
		if key != 13 {
			return false
		}
		w := t.window
		if !t.current() || w.gui.popup != t || t.frontForm() != id {
			return false
		}
		current := scene{w: w, tree: t}
		for _, method := range []string{"has_focus", "is_visible_in_tree", "is_editable"} {
			if current.integer(edit, method) == 0 {
				t.inputError = current.err
				return false
			}
		}
		if current.integer(edit, "has_ime_text") != 0 || current.err != nil {
			t.inputError = current.err
			return false
		}
		bound := t.signal.Value().(*signalTarget)
		if input, ok := bound.controlInput(id); ok && t.current() {
			input.Control, input.CloseFromEdit = -1, &group
			bound.inbox.Post(input)
		}
		return true
	})
	t.textSignals = append(t.textSignals, h)
	var failure C.x5_win_error
	if C.x5_edit_keys_listen(s.w.native, unsafe.Pointer(edit), C.uintptr_t(h), 1, &failure) == 0 {
		s.err = errors.New(C.GoString(&failure.text[0]))
	}
}

func (s *scene) listenTabNavigation(key gfc.PaintTarget, origin nodeRef) {
	w := s.w
	h := cgo.NewHandle(func(code int) bool {
		tree := w.gui
		if !tree.alive() || tree.tabMount == nil || tree.tabMount.nodes[key] != origin {
			return false
		}
		target, bound := tree.frame.TabFocusDestination(key, code == -9)
		if !bound {
			return false
		}
		current := scene{w: w, tree: tree}
		if current.integer(origin, "has_focus") != 0 && target.Owner != 0 {
			node := tree.tabMount.nodes[target]
			if node == nil {
				tree.inputError = fmt.Errorf("missing native Tab key destination %v", target)
				return true
			}
			if current.integer(node, "is_visible_in_tree") != 0 && current.integer(node, "get_focus_mode") != 0 {
				current.set(node, "grab_focus")
			}
		}
		if current.err != nil {
			tree.inputError = current.err
		}
		return true
	})
	s.tree.textSignals = append(s.tree.textSignals, h)
	var failure C.x5_win_error
	if C.x5_edit_keys_listen(s.w.native, unsafe.Pointer(origin), C.uintptr_t(h), 4, &failure) == 0 {
		s.err = errors.New(C.GoString(&failure.text[0]))
	}
}

//export x5_go_edit_key
func x5_go_edit_key(token C.uintptr_t, key C.int) C.int {
	if cgo.Handle(token).Value().(func(int) bool)(int(key)) {
		return 1
	}
	return 0
}
