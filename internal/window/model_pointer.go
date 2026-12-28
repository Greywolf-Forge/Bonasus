//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "pointer.h"
#include "slider.h"
#include "texture.h"
*/
import "C"

import (
	"errors"
	"runtime/cgo"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/processinput"
)

const (
	globalMove       = C.X5_MOUSE_MOVE
	globalLeftDown   = C.X5_LEFT_DOWN
	globalLeftUp     = C.X5_LEFT_UP
	globalRightDown  = C.X5_RIGHT_DOWN
	globalRightUp    = C.X5_RIGHT_UP
	globalMiddleDown = C.X5_MIDDLE_DOWN
	globalMiddleUp   = C.X5_MIDDLE_UP
	globalWheelUp    = C.X5_WHEEL_UP
	globalWheelDown  = C.X5_WHEEL_DOWN
)

func (w *Window) ProcessInputOwner() *processinput.Owner {
	if w.activity != nil {
		return w.activity.process
	}
	return &w.processInput
}

func (w *Window) observeControlKey(token string, pressed bool, modifiers uint32) {
	var code int32
	switch token {
	case "KB_UP":
		code = 0x64
	case "KB_PGUP":
		code = 0x65
	case "KB_LEFT":
		code = 0x66
	case "KB_RIGHT":
		code = 0x67
	case "KB_DOWN":
		code = 0x69
	case "KB_PGDN":
		code = 0x6a
	case "KB_SPACE":
		code = 57
	default:
		if len(token) != 4 || token[:3] != "KB_" || token[3] < 'A' || token[3] > 'Z' {
			return
		}
		code = 13 + int32(token[3]-'A')
	}
	state := processinput.Up
	if pressed {
		state = processinput.Down
	}
	w.ProcessInputOwner().ObserveKey(processinput.Record{InputType: code, State: state, X: -1, Y: -1, Modifiers: processinput.SourceModifiers(modifiers)})
}

func (s *scene) modelControl(parent nodeRef, screen uint64, index int, token cgo.Handle) nodeRef {
	if token == 0 || s.err != nil {
		return nil
	}
	if err := s.w.ensureControlPointer(); err != nil {
		s.err = err
		return nil
	}
	node := s.add(parent, "TextureButton")
	s.set(node, "set_anchors_and_offsets_preset", 15)
	s.set(node, "set_focus_mode", 0)
	s.set(node, "set_button_mask", 0)
	t := s.tree
	input := &gfc.Input{Frame: t.frame, Dialog: screen, Control: t.logicalSlot(screen, index)}
	if s.paintFrame != nil {
		input.Frame = s.paintFrame
	}
	if !input.ScreenHitTestable() {
		s.set(node, "set_mouse_filter", 2)
	}
	if t.modelControls == nil {
		t.modelControls = make(map[nodeRef]struct{})
	}
	if t.hoverTargets == nil {
		t.hoverTargets = make(map[nodeRef]*gfc.Input)
	}
	t.modelControls[node] = struct{}{}
	t.hoverTargets[node] = input
	return node
}

type modelPointer struct {
	hover, capture *gfc.Input
	buttons        uint8
}

func postModel(inbox inputSink, target *gfc.Input, pointer gfc.PrivateScenePointer, modifiers gfc.PointerModifiers) {
	in := *target
	in.PrivateScene = &pointer
	in.Pointer = modifiers
	inbox.Post(in)
}

func (p *modelPointer) setHover(inbox inputSink, hit *gfc.Input) {
	if p.hover == hit {
		return
	}
	if p.hover != nil && hit != nil && p.hover.SameButton(*hit) {
		p.hover = hit
		return
	}
	if p.hover != nil {
		postModel(inbox, p.hover, gfc.PrivateScenePointer{Kind: gfc.PrivateScenePointerLeave}, gfc.PointerModifiers{})
	}
	p.hover = hit
	if hit != nil {
		postModel(inbox, hit, gfc.PrivateScenePointer{Kind: gfc.PrivateScenePointerEnter}, gfc.PointerModifiers{})
	}
}

func (w *Window) modelHit() (*gfc.Input, error) {
	t := w.gui
	if !t.alive() || len(t.modelControls) == 0 {
		return nil, nil
	}
	var hover unsafe.Pointer
	var failure C.x5_win_error
	if C.x5_hover_control(w.native, unsafe.Pointer(t.root), &hover, &failure) == 0 {
		return nil, errors.New(C.GoString(&failure.text[0]))
	}
	if _, ok := t.modelControls[nodeRef(hover)]; !ok {
		return nil, nil
	}
	return t.hoverTargets[nodeRef(hover)], nil
}

func (w *Window) advanceModelPointer() error {
	p := &w.modelPointer
	if w.input == nil || !w.gui.alive() {
		*p = modelPointer{}
		return nil
	}
	if len(w.gui.modelControls) == 0 && p.capture == nil && p.hover == nil && w.ProcessInputOwner().QueryEmpty() {
		return nil
	}
	var focused C.int
	var failure C.x5_win_error
	if C.x5_button_window_focus(w.native, unsafe.Pointer(w.gui.root), &focused, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	if focused == 0 {
		w.ProcessInputOwner().ClearPressed()
		p.setHover(w.input, nil)
		return nil
	}
	if p.capture != nil {
		var live *gfc.Input
		for node := range w.gui.modelControls {
			if current := w.gui.hoverTargets[node]; current != nil && p.capture.SameButton(*current) {
				live = current
				break
			}
		}
		p.capture = live
		if live == nil {
			p.buttons = 0
		}
	}
	hit, err := w.modelHit()
	if err != nil {
		return err
	}
	p.setHover(w.input, hit)
	return nil
}

func (w *Window) routeModelPointer(op int, x, y int32, modifiers gfc.PointerModifiers) (bool, error) {
	p := &w.modelPointer
	if w.input == nil || !w.gui.alive() || len(w.gui.modelControls) == 0 && p.capture == nil ||
		w.buttonPointer.pressed != nil || w.alternatePointer.pressed != nil || w.staticScrollPress != nil ||
		op == globalMove && p.capture == nil || op == C.X5_INPUT_BOUNDARY {
		return false, nil
	}
	hit, err := w.modelHit()
	if err != nil {
		return false, err
	}

	if op == globalWheelUp || op == globalWheelDown {
		if hit == nil {
			return false, nil
		}
		if h := w.groundInput; h != nil {
			button := 4
			if op == globalWheelDown {
				button = 5
			}
			receive := h.handle.Value().(func(GroundEvent))
			receive(GroundEvent{Button: button, X: float32(x), Y: float32(y), Pressed: true, Alt: modifiers.Alt, Ctrl: modifiers.Ctrl, Shift: modifiers.Shift})
		}
		return true, nil
	}
	return p.route(w.input, hit, op, x, y, modifiers), nil
}

func (p *modelPointer) route(inbox inputSink, hit *gfc.Input, op int, x, y int32, modifiers gfc.PointerModifiers) bool {
	pointer := gfc.PrivateScenePointer{X: x, Y: y}
	target := p.capture
	switch op {
	case globalLeftDown, globalRightDown, globalMiddleDown:
		if target == nil {
			if hit == nil || !hit.SameButton(*hit) {
				return false
			}
			p.setHover(inbox, hit)
			p.capture, target = hit, hit
		}
		pointer.Kind = gfc.PrivateScenePointerDown
		if op == globalRightDown {
			pointer.Value = 1
		} else if op == globalMiddleDown {
			pointer.Value = 2
		}
		p.buttons |= 1 << pointer.Value
	case globalLeftUp, globalRightUp, globalMiddleUp:
		pointer.Kind = gfc.PrivateScenePointerUp
		if op == globalRightUp {
			pointer.Value = 1
		} else if op == globalMiddleUp {
			pointer.Value = 2
		}
		if target == nil || p.buttons&(1<<pointer.Value) == 0 {
			return false
		}
		p.buttons &^= 1 << pointer.Value
		if p.buttons == 0 {
			p.capture = nil
		}

		pointer.CandidateActivation = hit != nil && target.SameButton(*hit)
	case globalMove:
		if target == nil {
			return false
		}
		pointer.Kind = gfc.PrivateScenePointerMove
	default:
		return false
	}
	postModel(inbox, target, pointer, modifiers)
	return true
}
