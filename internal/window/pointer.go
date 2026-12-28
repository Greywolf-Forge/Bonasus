//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "pointer.h"
#include "scene.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"runtime/cgo"
	"unsafe"
)

type GroundEvent struct {
	Key                               string
	Button                            int
	X, Y                              float32
	Pressed, Alt, Shift, Ctrl, Double bool
	DoubleClickMillis                 uint32
	Motion, Ground, GUIHit            bool
	HeldButtons                       uint32
}

func (s *scene) dialogPointer(control nodeRef, use func(GroundEvent)) error {
	if !s.checkNativeGuard() {
		return s.err
	}
	s.retainSignalEmitter(control)
	if s.err != nil {
		return s.err
	}
	h := cgo.NewHandle(func(event GroundEvent) {
		if s.checkNativeGuard() {
			use(event)
		}
	})
	s.tree.textSignals = append(s.tree.textSignals, h)
	var fail C.x5_win_error
	var ok C.int
	err := s.w.withNativeCall(func() {
		ok = C.x5_control_local_pointer(s.w.native, unsafe.Pointer(control), C.uintptr_t(h), &fail)
	})
	if ok == 0 {
		err = errors.Join(err, errors.New(C.GoString(&fail.text[0])))
	}
	return errors.Join(s.err, err)
}

type GroundInput struct {
	w      *Window
	node   nodeRef
	handle cgo.Handle
	held   uint32
}

func (h *GroundInput) observe(e GroundEvent) {
	if h == nil || e.Key != "" {
		return
	}
	if e.Motion {
		h.held &= e.HeldButtons
		return
	}
	if e.Button < 1 || e.Button > 3 {
		return
	}
	bit := uint32(1) << (e.Button - 1)
	if e.Pressed {
		h.held |= bit
	} else {
		h.held &^= bit
	}
}

func (h *GroundInput) heldButtons() uint32 {
	if h == nil {
		return 0
	}
	return h.held
}

func (w *Window) ListenGround(receive func(GroundEvent)) (*GroundInput, error) {
	if err := w.check(); err != nil {
		return nil, err
	}
	if w.groundInput != nil {
		return nil, errors.New("window already has a ground input receiver")
	}
	if receive == nil {
		return nil, errors.New("missing map input receiver")
	}
	var root unsafe.Pointer
	var fail C.x5_win_error
	if C.x5_scene_parent(w.native, &root, &fail) == 0 {
		return nil, errors.New(C.GoString(&fail.text[0]))
	}
	s := scene{w: w}
	node := s.add(nodeRef(root), "Control")
	if s.err != nil {
		return nil, s.err
	}
	h := &GroundInput{w: w, node: node}
	h.handle = cgo.NewHandle(func(e GroundEvent) {
		h.observe(e)
		receive(e)
	})
	s.set(nodeRef(root), "move_child", node, 0)
	s.set(node, "set_anchors_and_offsets_preset", 15)
	s.set(node, "set_focus_mode", 2)
	s.set(node, "grab_focus")
	if s.err != nil {
		h.Close()
		return nil, s.err
	}

	const keyRelay = `extends Control
signal world_key(event)
signal world_motion(event)
func _input(event: InputEvent) -> void:
 if event is InputEventMouseMotion:
  world_motion.emit(event)
 if event is InputEventMouse and Input.mouse_mode == Input.MOUSE_MODE_CAPTURED:
  get_viewport().set_input_as_handled()
 elif event is InputEventKey and event.pressed and event.physical_keycode in [KEY_TAB, KEY_BACKTAB]:
  var focus = get_viewport().gui_get_focus_owner()
  if focus is LineEdit or focus is TextEdit:
   return
  get_viewport().set_input_as_handled()
  if not event.echo:
   world_key.emit(event)
func _unhandled_key_input(event: InputEvent) -> void:
 world_key.emit(event)
`
	relay := C.CString(keyRelay)
	defer C.free(unsafe.Pointer(relay))
	if C.x5_control_pointer(w.native, unsafe.Pointer(node), C.uintptr_t(h.handle), relay, 1, &fail) == 0 {
		h.Close()
		return nil, errors.New(C.GoString(&fail.text[0]))
	}

	s.set(node, "set_process_unhandled_key_input", true)
	s.set(node, "set_process_input", true)
	if s.err != nil {
		h.Close()
		return nil, s.err
	}
	w.groundInput = h
	return h, nil
}

func (h *GroundInput) Cursor() (x, y int, over bool, err error) {
	if err = h.w.check(); err != nil {
		return
	}
	var active C.int
	var xy [2]C.float
	var f C.x5_win_error
	if C.x5_ground_hover(h.w.native, unsafe.Pointer(h.node), &active, &xy[0], &f) == 0 {
		return 0, 0, false, errors.New(C.GoString(&f.text[0]))
	}
	return int(xy[0]), int(xy[1]), active != 0, nil
}
func (h *GroundInput) Focus() error {
	if e := h.w.check(); e != nil {
		return e
	}
	s := scene{w: h.w}
	s.set(h.node, "set_focus_mode", 2)
	s.set(h.node, "grab_focus")
	return s.err
}
func (h *GroundInput) Close() error {
	if h == nil || h.node == nil {
		return nil
	}
	if err := h.w.check(); err != nil {
		return err
	}
	C.x5_scene_destroy(h.w.native, unsafe.Pointer(h.node))
	h.node = nil
	if h.w.groundInput == h {
		h.w.groundInput = nil
	}
	h.handle.Delete()
	return nil
}

//export x5_go_pointer_event
func x5_go_pointer_event(t C.uintptr_t, button C.int, x, y C.float, pressed, alt, shift, ctrl, doubled C.int) {
	receive := cgo.Handle(t).Value().(func(GroundEvent))

	const x11DoubleClickMillis = 400
	receive(GroundEvent{Button: int(button), Double: doubled != 0, DoubleClickMillis: x11DoubleClickMillis, X: float32(x), Y: float32(y), Pressed: pressed != 0, Alt: alt != 0, Shift: shift != 0, Ctrl: ctrl != 0})
}

//export x5_go_pointer_motion
func x5_go_pointer_motion(t C.uintptr_t, x, y C.float, ground, guiHit C.int, buttons C.uint32_t) {
	receive := cgo.Handle(t).Value().(func(GroundEvent))
	receive(GroundEvent{Motion: true, X: float32(x), Y: float32(y), Ground: ground != 0, GUIHit: guiHit != 0, HeldButtons: uint32(buttons) & 3})
}

//export x5_go_key_event
func x5_go_key_event(t C.uintptr_t, code, location C.int, x, y C.float, pressed, alt, shift, ctrl C.int) {
	token := keyToken(int(code), int(location))
	if token == "" {
		return
	}
	receive := cgo.Handle(t).Value().(func(GroundEvent))
	receive(GroundEvent{Key: token, X: float32(x), Y: float32(y), Pressed: pressed != 0, Alt: alt != 0, Shift: shift != 0, Ctrl: ctrl != 0})
}
