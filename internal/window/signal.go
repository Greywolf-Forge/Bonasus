//go:build libgodot && linux && amd64 && cgo

package window

/*
#include <stdlib.h>
#include "gfc_signal.h"
*/
import "C"

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"errors"
	"fmt"
	"maps"
	"math"
	"runtime/cgo"
	"unsafe"
)

type screenCellTarget struct {
	widget  int
	address gfc.CellAddress
}
type tabValueControl struct {
	key                           gfc.PaintTarget
	toggle                        *tabToggleSkin
	slider                        *attachedSliderSkin
	sliderStyle                   theme.Style
	radio                         *tabRadioGroup
	combo                         *tabComboFace
	source                        gfc.ControlSource
	node, allocation              nodeRef
	choice                        int32
	reportIndex                   int
	minimum, maximum, shown, sent int32
	vertical, checkbox, dropdown  bool
}

func (s *tabValueControl) position(v int32) int32 {
	v = s.bounded(v)
	if s.vertical {
		return int32(int64(s.minimum) + int64(s.maximum) - int64(v))
	}
	return v
}

func (s *tabValueControl) bounded(v int32) int32 {
	if s.dropdown && (v < 0 || v > s.maximum) {
		return -1
	}
	if s.checkbox && v != 0 {
		return 1
	}
	return max(s.minimum, min(s.maximum, v))
}

func (s *tabValueControl) input(in *gfc.Input) bool {
	in.Value = s.position(in.Value)

	if !s.dropdown && !s.checkbox && in.Value == s.shown {
		return false
	}
	s.shown, s.sent = in.Value, in.Value
	if s.slider != nil {
		s.slider.valueChanged(in.Value)
	}
	in.ControlSource = &s.source
	return true
}

func (s *tabValueControl) present(value int32, source *gfc.ControlSource) bool {
	if source == &s.source && value != s.sent {
		return false
	}
	value = s.bounded(value)
	if value == s.shown {
		return false
	}
	s.shown = value
	if s.slider != nil {
		s.slider.valueChanged(value)
	}
	return true
}

type inputSink interface{ Post(gfc.Input) }

type signalTarget struct {
	popup  *DialogTree
	tree   *DialogTree
	cells  []screenCellTarget
	drafts map[uint64]map[int32]string
	spins  map[uint64]map[int32]*formSpinState
	pulls  map[uint64]formPullDownGroups
	frame  *gfc.Frame
	inbox  inputSink
}

func (w *Window) Listen(inbox inputSink) error {
	if e := w.check(); e != nil {
		return e
	}
	w.input = inbox
	return nil
}

func (s *scene) listenCell(node, container nodeRef, dialog uint64, index int, token cgo.Handle) {
	s.listen(node, dialog, index, "Button", token)
	if s.err == nil {
		hit := s.tree.buttonTargets[node]
		hit.helpAnchor = container
		s.tree.buttonTargets[node] = hit
	}
}

func (s *scene) listen(node nodeRef, dialog uint64, index int, kind string, token cgo.Handle) {
	if token == 0 || s.err != nil {
		return
	}
	if (kind == "Button" || kind == "CheckBox" || kind == "RadioButton") && s.tree != nil && s.tree.frame != nil && token.Value().(*signalTarget).drafts == nil {
		in := &gfc.Input{Frame: s.tree.frame, Dialog: dialog, Control: index}
		if s.paintFrame != nil {
			in.Frame = s.paintFrame
		}
		if index < 0 && !in.IsTabWindowButton() {
			v := token.Value().(*signalTarget).cells[-index-1]
			in.Control = v.widget
			in.Cell = &v.address
		}
		target := token.Value().(*signalTarget)
		in.Control = s.tree.logicalSlot(dialog, in.Control)
		target.tree = s.tree
		if s.tree.buttonTargets == nil {
			s.tree.buttonTargets = make(map[nodeRef]buttonTarget)
		}
		s.tree.buttonTargets[node] = buttonTarget{input: *in, checkbox: kind == "CheckBox", radio: kind == "RadioButton"}
		if e := s.w.listenControl(node, token); e != nil {
			s.err = e
			return
		}
		if in.IsScreen() {
			if s.tree.hoverTargets == nil {
				s.tree.hoverTargets = make(map[nodeRef]*gfc.Input)
			}
			s.tree.hoverTargets[node] = in
		}
	}
	var signal string
	switch kind {
	case "GenericTabs":
		signal = "tab_changed"
	case "Button", "RadioButton":
		signal = "pressed"
	case "CheckBox":
		signal = "toggled"
	case "DropDown":
		signal = "item_selected"
	case "HSlider", "VSlider":
		signal = "value_changed"
	default:
		return
	}
	name := C.CString(signal)
	defer C.free(unsafe.Pointer(name))
	var e C.x5_win_error
	if C.x5_scene_listen(s.w.native, unsafe.Pointer(node), name, C.uintptr_t(token), C.uint64_t(dialog), C.int64_t(index), &e) == 0 {
		s.err = fmt.Errorf("connect %s.%s: %w", kind, signal, errors.New(C.GoString(&e.text[0])))
	}
}

func (s *scene) notice(node nodeRef, signal string, callback func()) {
	s.noticeRetained(node, signal, callback, func(h cgo.Handle) {
		s.tree.textSignals = append(s.tree.textSignals, h)
	})
}

func (s *scene) noticeRetained(node nodeRef, signal string, callback func(), keep func(cgo.Handle)) {
	if !s.checkNativeGuard() {
		return
	}
	h := cgo.NewHandle(func(int32) { callback() })
	keep(h)
	name := C.CString(signal)
	defer C.free(unsafe.Pointer(name))
	var failure C.x5_win_error
	var ok C.int
	callErr := s.w.withNativeCall(func() {
		ok = C.x5_scene_notice(s.w.native, unsafe.Pointer(node), name, C.uintptr_t(h), &failure)
	})
	if ok == 0 {
		s.err = fmt.Errorf("connect notification %s: %s", signal, C.GoString(&failure.text[0]))
	}
	s.err = errors.Join(s.err, callErr)
	s.checkNativeGuard()
}

func (s *scene) rectButton(parent nodeRef, dialog uint64, index int, token cgo.Handle) nodeRef {
	button := s.add(parent, "TextureButton")
	s.set(button, "set_anchors_and_offsets_preset", 15)
	s.listen(button, dialog, index, "Button", token)
	return button
}

func (bound *signalTarget) controlInput(id uint64) (gfc.Input, bool) {
	input := gfc.Input{
		Frame: bound.frame, Dialog: id, Edits: maps.Clone(bound.drafts[id]),
		Spins: formSpinValues(bound.spins[id]), PullDowns: formPullDownValues(bound.pulls[id]),
	}
	ok := bound.collectChoices(&input)
	return input, ok
}

//export x5_go_window_signal
func x5_go_window_signal(token C.uintptr_t, id C.uint64_t, index C.int64_t, value C.int64_t) {
	target := cgo.Handle(token).Value()
	if value < math.MinInt32 || value > math.MaxInt32 {
		return
	}
	if selectItem, ok := target.(func(int32)); ok {
		selectItem(int32(value))
		return
	}
	bound := target.(*signalTarget)
	if controlInputTraceEnabled {
		observeControlInput("native-signal", map[string]any{"Dialog": uint64(id), "Index": int64(index), "Value": int64(value), "Tree": controlInputTree(bound.tree), "Alive": bound.alive()})
	}
	if !bound.alive() {
		return
	}
	input, ok := bound.controlInput(uint64(id))
	if !ok {
		if controlInputTraceEnabled {
			observeControlInput("signal-refused-choices", map[string]any{"Dialog": input.Dialog})
		}
		return
	}
	input.Value = int32(value)
	post := true
	if index < 0 {
		input.Control = int(index)

		if bound.drafts != nil || !input.IsTabWindowButton() {
			slot := uint64(-(index + 1))
			if slot >= uint64(len(bound.cells)) {
				return
			}
			cell := bound.cells[slot]
			input.Control, input.Cell = cell.widget, &cell.address
		}
	} else {
		if uint64(index) > uint64(math.MaxInt) {
			return
		}
		input.Control = int(index)
		if bound.tree != nil {
			control := bound.tree.tabValues[gfc.PaintTarget{Owner: input.Dialog, Index: input.Control}]
			if control != nil {
				if control.radio != nil {
					var err error
					post, err = bound.tree.activateRadio(control, &input)
					if err != nil {
						bound.tree.inputError = err
					}
				} else if !control.input(&input) {
					return
				} else if control.toggle != nil && bound.tree.root != nil && bound.tree.window.gui == bound.tree {
					view := scene{w: bound.tree.window, tree: bound.tree}
					if err := control.toggle.refreshCaption(&view); err != nil {
						bound.tree.inputError = err
					}
				}
				if !bound.alive() {
					return
				}
				if control.combo != nil {
					s := scene{w: bound.tree.window, tree: bound.tree}
					control.combo.present(&s, control.shown)
					if s.err != nil {
						bound.tree.inputError = s.err
						return
					}
				}
			}
		}
	}
	if !bound.alive() {
		return
	}
	if bound.tree != nil {
		input.Control = bound.tree.logicalSlot(input.Dialog, input.Control)
		w := bound.tree.window
		if pending := w.pendingRelease; pending != nil && pending.tree == bound.tree && input.SameButton(pending.target.input) {
			input.Pointer = pending.target.input.Pointer
			w.pendingRelease = nil
			w.nativeButtonEdge = nil
		} else if edge := w.nativeButtonEdge; edge != nil && input.SameButton(edge.input) {
			input.Pointer = edge.input.Pointer
			w.nativeButtonEdge = nil
		}
	}

	if post {
		bound.inbox.Post(input)
		if controlInputTraceEnabled {
			observeControlInput("signal-posted", controlInputIdentity(input))
		}
	} else if controlInputTraceEnabled {
		observeControlInput("signal-no-command", controlInputIdentity(input))
	}
}

func (bound *signalTarget) alive() bool {
	return (bound.tree == nil || bound.tree.alive()) &&
		(bound.popup == nil || bound.popup.alive())
}
