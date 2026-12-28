//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "slider.h"
#include "pointer.h"
#include "texture.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"runtime/cgo"
	"unsafe"

	"bonasusx5/internal/gfc"
)

type buttonTarget struct {
	input      gfc.Input
	helpAnchor nodeRef
	checkbox   bool
	radio      bool
	multiCell  bool
}
type buttonPointer struct {
	pressed *buttonTarget
	over    nodeRef

	armed bool
}

func (t *buttonTarget) plain() bool {
	return t != nil && !t.checkbox && !t.radio && !t.multiCell && t.input.Cell == nil
}

type buttonRelease struct {
	tree   *DialogTree
	node   nodeRef
	target buttonTarget
}

func (w *Window) ensureControlPointer() error {
	var f C.x5_win_error
	if w.controlListener == 0 {
		h := cgo.NewHandle(w)
		if C.x5_control_pointer_listen(w.native, nil, 1, C.uintptr_t(h), &f) == 0 {
			h.Delete()
			return errors.New(C.GoString(&f.text[0]))
		}
		w.controlListener = h
	}
	return nil
}
func (w *Window) listenControl(node nodeRef, owner cgo.Handle) error {
	if err := w.ensureControlPointer(); err != nil {
		return err
	}
	var f C.x5_win_error
	if C.x5_control_pointer_listen(w.native, unsafe.Pointer(node), 0, C.uintptr_t(owner), &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	return nil
}

//export x5_go_control_pointer
func x5_go_control_pointer(raw C.uintptr_t, object unsafe.Pointer, op C.int, x, y C.float, mask, code, location, pressed, echo C.int) C.int {
	modifiers := gfc.PointerModifiers{Present: true, Alt: mask&1 != 0, Ctrl: mask&2 != 0, Shift: mask&4 != 0}
	owner := cgo.Handle(raw).Value()
	key := gfc.ScreenKey{Token: keyToken(int(code), int(location)), Down: pressed != 0, Alt: mask&1 != 0, Ctrl: mask&2 != 0, Shift: mask&4 != 0}
	switch t := owner.(type) {
	case *signalTarget:
		if controlInputTraceEnabled && (op == 1 || op == 4) {
			observeControlInput("local-edge", map[string]any{"Op": int(op), "Object": fmt.Sprintf("%p", object), "X": float32(x), "Y": float32(y), "Tree": controlInputTree(t.tree)})
		}
		if !t.tree.alive() || t.tree.window.gui != t.tree {
			if controlInputTraceEnabled && (op == 1 || op == 4) {
				observeControlInput("local-refused-tree", controlInputTree(t.tree))
			}
			return 0
		}
		w := t.tree.window
		if op == 1 && w.activity != nil {
			if err := w.activity.pointer(t.tree, nodeRef(object)); err != nil {
				t.tree.inputError = err
				return 1
			}
		}
		w.nativeButtonEdge = nil
		if op == 1 {
			if pressed, err := w.pressWindow(t, nodeRef(object), float32(x), float32(y)); err != nil {
				t.tree.inputError = err
				return 1
			} else if pressed {
				return 1
			}
		}
		if m := t.tree.tabMount; m != nil {
			for _, skin := range m.skins {
				if skin.bar == nodeRef(object) {
					consumed, err := skin.pointer(t, int(op), float32(x), float32(y))
					if err != nil {
						t.tree.inputError = err
						return 1
					}
					if consumed {
						return 1
					}
					return 0
				}
			}
		}
		for _, control := range t.tree.tabValues {
			if v := control.slider; v != nil && (nodeRef(object) == control.node || nodeRef(object) == v.input || nodeRef(object) == v.hit || nodeRef(object) == v.grip) {
				consumed, err := v.localInput(int(op), float32(x), float32(y), key, echo != 0)
				if err != nil {
					t.tree.inputError = err
					return 1
				}
				if consumed {
					return 1
				}
				return 0
			}
		}
		if op == 5 {
			return 0
		}
		node := nodeRef(object)
		if table, ok := t.tree.simpleTables[node]; ok {
			if op != 1 {
				return 0
			}
			s := scene{w: w}
			rect := s.observedRect(node)
			if s.err != nil {
				t.tree.inputError = s.err
				return 0
			}
			if cell, ok := table.at(float32(x)-rect[0], float32(y)-rect[1]); ok {
				in := table.input
				in.Control = t.tree.logicalSlot(in.Dialog, in.Control)
				in.Frame, in.Pointer, in.Cell = t.tree.frame, modifiers, &cell
				t.inbox.Post(in)
				return 1
			}
			return 0
		}
		target, ok := t.tree.buttonTargets[node]

		if op == 7 {
			if ok && w.buttonPointer.pressed == nil {
				target.input.Frame = t.tree.frame
				in, accepted := target.input.AlternateButton()
				if !accepted {
					return 0
				}
				s := scene{w: w}
				if s.integer(node, "is_disabled") == 0 {
					target.input = in
					w.alternatePointer = buttonPointer{pressed: &target, over: node}
				}
				if s.err != nil {
					t.tree.inputError = s.err
				}
			}
			return 0
		}
		if op == 4 {
			if ok {
				target.input.Frame = t.tree.frame
				target.input.Pointer = modifiers
				w.nativeButtonEdge = &target
			}
			return 0
		}
		s := scene{w: w}
		if ok {
			disabled := s.integer(node, "is_disabled")
			if disabled == 0 {
				mode := s.integer(node, "get_action_mode")
				if mode != 0 {
					target.input.Frame = t.tree.frame
					w.buttonPointer = buttonPointer{pressed: &target, over: node, armed: true}
					s.err = errors.Join(s.err, w.refreshButtonPointerPaint(&target))
				}
				if controlInputTraceEnabled {
					observeControlInput("local-arm", map[string]any{"Target": controlInputIdentity(target.input), "Disabled": disabled, "ActionMode": mode, "StoredPress": controlInputPress(w.buttonPointer.pressed), "Error": fmt.Sprint(s.err)})
				}
			} else if controlInputTraceEnabled {
				observeControlInput("local-disabled", map[string]any{"Target": controlInputIdentity(target.input), "Disabled": disabled, "Error": fmt.Sprint(s.err)})
			}
		} else if controlInputTraceEnabled {
			observeControlInput("local-no-button-target", map[string]any{"Object": fmt.Sprintf("%p", node)})
		}
		if s.err != nil {
			t.tree.inputError = s.err
		}
	case *Window:
		if controlInputTraceEnabled && (op == C.X5_LEFT_UP || op == C.X5_LEFT_DOWN) {
			t.observeGlobalControlInput(nodeRef(object), int(op), float32(x), float32(y))
		}
		if controlInputTraceEnabled && op == 3 {
			observeControlInput("global-release", map[string]any{"X": float32(x), "Y": float32(y), "Tree": controlInputTree(t.gui), "Press": controlInputPress(t.buttonPointer.pressed), "Pending": t.pendingRelease != nil})
		}

		t.nativeButtonEdge = nil
		if e := t.finishButtonRelease(); e != nil {
			if t.gui != nil {
				t.gui.inputError = e
			}
			return 1
		}

		if op == C.X5_RIGHT_DOWN {
			t.alternatePointer = buttonPointer{}
		}
		scrollReceipt := t.staticScrollPress
		if consumed, err := t.staticScrollPointer(int(op), float32(x), float32(y)); err != nil {
			if scrollReceipt != nil && scrollReceipt.table != nil {
				scrollReceipt.table.table.fail(err)
			} else if scrollReceipt != nil && scrollReceipt.key.document != nil {
				scrollReceipt.key.document.fail(err)
			} else if t.gui != nil {
				t.gui.inputError = err
			}
			return 1
		} else if consumed {
			return 1
		}

		attached := t.sliderPointer.attached
		if consumed, err := t.attachedSliderPointer(int(op), float32(x), float32(y)); err != nil {
			if attached != nil {
				attached.owner.fail(err)
			}
			return 1
		} else if consumed {
			return 1
		}
		if err := t.dragWindow(int(op), float32(x), float32(y)); err != nil {
			if t.gui != nil {
				t.gui.inputError = err
			}
			return 1
		}
		if handled, err := t.routeModelPointer(int(op), int32(x), int32(y), modifiers); err != nil {
			if t.gui != nil {
				t.gui.inputError = err
			}
			return 1
		} else if handled {
			return 1
		}
		if op >= C.X5_LEFT_DOWN {
			return 0
		}
		if op == C.X5_RIGHT_UP {
			p := &t.alternatePointer
			if e := t.updateButtonHit(p); e != nil {
				if t.gui != nil {
					t.gui.inputError = e
				}
			} else if p.over != nil {
				in := p.pressed.input
				in.Pointer = modifiers
				t.input.Post(in)
			}
			*p = buttonPointer{}
			return 0
		}
		if op == C.X5_RIGHT_DOWN {
			t.alternatePointer = buttonPointer{}
			return 0
		}
		if op == C.X5_INPUT_BOUNDARY {
			return 0
		}
		if op == 2 && t.buttonPointer.pressed.plain() {
			press := t.buttonPointer.pressed
			if err := t.updateButtonHit(&t.buttonPointer); err != nil {
				if t.gui != nil {
					t.gui.inputError = err
				}
				return 0
			}
			t.buttonPointer.armed = t.buttonPointer.over != nil

			if err := t.refreshButtonPointerPaint(press); err != nil && t.gui != nil {
				t.gui.inputError = err
			}
		}
		if op == 3 {
			t.staticArrowPress = nil
			if e := t.releaseStaticEditLinks(float32(x), float32(y), modifiers); e != nil {
				if t.gui != nil {
					t.gui.inputError = e
				}
				return 0
			}
			press := t.buttonPointer.pressed
			if e := t.releaseButton(modifiers); e != nil && t.gui != nil {
				t.gui.inputError = e
			}

			if e := t.refreshButtonPointerPaint(press); e != nil && t.gui != nil {
				t.gui.inputError = e
			}
		}
		sliderEvent(t, int(op), float32(x), float32(y))
	case *attachedSliderSkin:
		consumed, err := t.localInput(int(op), float32(x), float32(y), key, echo != 0)
		if err != nil {
			t.owner.fail(err)
			return 1
		}
		if consumed {
			return 1
		}
	case *sliderVisual:
		if op == 1 {
			sliderEvent(t, int(op), float32(x), float32(y))
		}
	}
	return 0
}

func (t *DialogTree) liveButton(node nodeRef) (buttonTarget, bool) {
	if !t.alive() {
		return buttonTarget{}, false
	}
	hit, ok := t.buttonTargets[node]
	if ok && !hit.input.IsScreen() {
		hit.input.Frame = t.frame
	}
	return hit, ok
}

func (s *scene) plainButtonHold(b *buttonVisual) (known, armed bool) {
	p := &s.w.buttonPointer
	if s.w.input == nil || !p.pressed.plain() || !s.tree.alive() ||
		s.tree.inputError != nil || b.toggle != nil || b.toggles {
		return false, false
	}
	hit, ok := s.tree.buttonTargets[b.control]
	if !ok || !hit.plain() {
		return false, false
	}
	hit.input.Frame = s.tree.frame
	if s.paintFrame != nil {
		hit.input.Frame = s.paintFrame
	}
	if !p.pressed.input.SameButton(hit.input) || s.integer(b.control, "is_toggle_mode") != 0 {
		return false, false
	}
	return true, p.armed
}

func (w *Window) refreshButtonPointerPaint(press *buttonTarget) error {
	if !press.plain() || !w.gui.alive() || w.input == nil {
		return nil
	}
	for _, tree := range []*DialogTree{w.gui, w.gui.popup} {
		if !tree.alive() {
			continue
		}
		if tree.inputError != nil {
			return tree.inputError
		}
		for _, b := range tree.buttons {
			if b.toggle != nil || b.toggles {
				continue
			}
			hit, ok := tree.liveButton(b.control)
			if !ok || !hit.plain() || !press.input.SameButton(hit.input) {
				continue
			}
			s := scene{w: w, tree: tree}
			if s.integer(b.control, "is_toggle_mode") == 0 {
				b.refresh(&s, b.windowActive)
			}
			return s.err
		}
	}
	return nil
}

func (w *Window) advanceButtonPointer() error {
	if err := w.advanceModelPointer(); err != nil {
		return err
	}
	if err := w.updateButtonHit(&w.buttonPointer); err != nil {
		return err
	}
	return w.updateButtonHit(&w.alternatePointer)
}

func (w *Window) updateButtonHit(p *buttonPointer) error {
	p.over = nil
	if p.pressed == nil {
		return nil
	}
	if !w.gui.alive() || w.input == nil || !p.pressed.input.Frame.SameOwner(w.gui.frame) {
		if controlInputTraceEnabled {
			observeControlInput("hit-refused-owner", map[string]any{"Tree": controlInputTree(w.gui), "InputSink": w.input != nil, "Press": controlInputPress(p.pressed)})
		}
		*p = buttonPointer{}
		return nil
	}
	var active C.int
	var hover unsafe.Pointer
	var f C.x5_win_error
	root := unsafe.Pointer(w.gui.root)
	if C.x5_button_window_focus(w.native, root, &active, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	if active == 0 {
		if controlInputTraceEnabled {
			observeControlInput("hit-unfocused", map[string]any{"Press": controlInputPress(p.pressed)})
		}
		*p = buttonPointer{}
		return nil
	}
	if C.x5_hover_control(w.native, root, &hover, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	node := nodeRef(hover)
	if controlInputTraceEnabled {
		observeControlInput("hit-native-hover", map[string]any{"Object": fmt.Sprintf("%p", node), "Press": controlInputPress(p.pressed)})
	}
	target, ok := w.gui.liveButton(node)
	if ok && p.pressed.input.SameButton(target.input) {
		s := scene{w: w}
		disabled := s.integer(node, "is_disabled")
		if disabled == 0 {
			p.over = node
		}
		if controlInputTraceEnabled {
			observeControlInput("hit-matched", map[string]any{"Target": controlInputIdentity(target.input), "Disabled": disabled, "Error": fmt.Sprint(s.err)})
		}
		return s.err
	}
	if controlInputTraceEnabled {
		observeControlInput("hit-no-matching-button", map[string]any{"Object": fmt.Sprintf("%p", node), "LiveButton": ok, "Current": controlInputIdentity(target.input), "Press": controlInputPress(p.pressed)})
	}
	return nil
}
func (w *Window) releaseButton(modifiers gfc.PointerModifiers) error {
	p := &w.buttonPointer
	defer func() { *p = buttonPointer{} }()
	if p.pressed == nil || !w.gui.alive() {
		return nil
	}
	if e := w.updateButtonHit(p); e != nil || p.over == nil {
		return e
	}
	target := *p.pressed
	target.input.Pointer = modifiers
	w.pendingRelease = &buttonRelease{w.gui, p.over, target}
	if controlInputTraceEnabled {
		observeControlInput("release-captured", map[string]any{"Object": fmt.Sprintf("%p", p.over), "Target": controlInputIdentity(target.input)})
	}
	return nil
}

func (w *Window) finishButtonRelease() error {
	p := w.pendingRelease
	w.pendingRelease = nil
	if p == nil || !p.tree.current() || w.gui != p.tree || w.input == nil {
		if controlInputTraceEnabled && p != nil {
			observeControlInput("release-refused-tree", map[string]any{"Tree": controlInputTree(p.tree), "InputSink": w.input != nil, "Target": controlInputIdentity(p.target.input)})
		}
		return nil
	}

	current, live := p.tree.liveButton(p.node)
	if !live || !p.target.input.SameButton(current.input) {
		if controlInputTraceEnabled {
			observeControlInput("release-retired-target", map[string]any{"LiveButton": live, "Target": controlInputIdentity(p.target.input), "Current": controlInputIdentity(current.input)})
		}
		return nil
	}
	in := p.target.input
	if p.target.radio {
		control := p.tree.tabValues[gfc.PaintTarget{Owner: in.Dialog, Index: in.Control}]
		if control == nil || control.radio == nil {
			return errors.New("missing retained radio at physical release")
		}
		post, err := p.tree.activateRadio(control, &in)
		if err == nil && post && p.tree.current() {
			w.input.Post(in)
		}
		return err
	}
	s := scene{w: w, tree: p.tree}
	if s.integer(p.node, "is_toggle_mode") != 0 {
		checked := s.integer(p.node, "is_pressed") == 0
		if p.target.checkbox {
			if checked {
				in.Value = 1
			}
			s.set(p.node, "set_pressed_no_signal", checked)
			if s.err != nil || !p.tree.current() {
				return s.err
			}
			if control := p.tree.tabValues[gfc.PaintTarget{Owner: in.Dialog, Index: in.Control}]; control != nil {
				control.input(&in)
				if control.toggle != nil {
					s.err = errors.Join(s.err, control.toggle.refreshCaption(&s))
				}
			}
		} else {

			s.set(p.node, "set_pressed", checked)
		}
	}
	if s.err != nil {
		return s.err
	}
	if p.tree.current() {
		w.input.Post(in)
		if controlInputTraceEnabled {
			observeControlInput("release-posted", controlInputIdentity(in))
		}
	}
	return nil
}

//export x5_go_control_key
func x5_go_control_key(raw C.uintptr_t, code, location, pressed, echo, modifiers C.int) C.int {
	w, ok := cgo.Handle(raw).Value().(*Window)
	if !ok {
		return 0
	}
	w.nativeButtonEdge = nil
	if err := w.finishButtonRelease(); err != nil {
		if w.gui != nil {
			w.gui.inputError = err
		}
		return 1
	}
	token := keyToken(int(code), int(location))
	if echo == 0 {
		w.observeControlKey(token, pressed != 0, uint32(modifiers))
	}
	if pressed == 0 {
		return 0
	}
	switch token {
	case "KB_RETURN", "KB_NUMPADENTER":
		if echo == 0 && modifiers == 0 && w.gui != nil && w.gui.popup.acceptSpinForm() {
			return 1
		}
		return 0
	case "KB_ESCAPE":

	default:
		return 0
	}
	scrollReceipt := w.staticScrollPress
	consumed, err := w.finishStaticScroll(true)
	if err != nil {
		if scrollReceipt != nil && scrollReceipt.table != nil {
			scrollReceipt.table.table.fail(err)
		} else if scrollReceipt != nil && scrollReceipt.key.document != nil {
			scrollReceipt.key.document.fail(err)
		} else if w.gui != nil {
			w.gui.inputError = err
		}
		return 1
	}
	if consumed {
		return 1
	}
	if echo == 0 && w.gui != nil && w.gui.popup.cancelFrontForm() {
		return 1
	}
	return 0
}

func (w *Window) cancelTabButtons(tree *DialogTree, owner uint64, page int) {
	matches := func(target *buttonTarget) bool {
		if target == nil || tree == nil || target.input.IsScreen() || target.input.Dialog != owner || !target.input.Frame.SameOwner(tree.frame) {
			return false
		}
		d, ok := target.input.Frame.Dialog(owner)
		index := target.input.Control
		if target.input.IsTabWindowButton() {
			return page < 0
		}
		if !ok || index < 0 || index >= len(d.Nodes) {
			return false
		}
		kind := d.Nodes[index].Kind
		if kind != "Button" && kind != "CheckBox" && kind != "RadioButton" {
			return false
		}
		if page < 0 {
			return true
		}
		for i := index; i >= 0; i = d.Nodes[i].Parent {
			if i == page && d.Nodes[i].Kind == "TabItem" {
				return true
			}
		}
		return false
	}
	if matches(w.buttonPointer.pressed) {
		w.buttonPointer = buttonPointer{}
	}
	if w.pendingRelease != nil && matches(&w.pendingRelease.target) {
		w.pendingRelease = nil
	}
	if matches(w.nativeButtonEdge) {
		w.nativeButtonEdge = nil
	}

	for key, c := range tree.tabValues {
		if c != nil && c.toggle != nil && c.toggle.down && matches(&buttonTarget{input: gfc.Input{Frame: tree.frame, Dialog: key.Owner, Control: key.Index}}) {
			c.toggle.down, c.toggle.dirty = false, true
		}
	}
}
