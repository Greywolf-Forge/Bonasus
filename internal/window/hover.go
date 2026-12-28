//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "pointer.h"
*/
import "C"

import (
	"bonasusx5/internal/gfc"
	"errors"
	"unsafe"
)

func (t *DialogTree) WidgetAtPointer() (*gfc.Input, error) {
	if !t.alive() {
		return nil, nil
	}
	if e := t.window.check(); e != nil {
		return nil, e
	}
	var object unsafe.Pointer
	var f C.x5_win_error
	if C.x5_hover_control(t.window.native, unsafe.Pointer(t.root), &object, &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	if t.popup.alive() {
		if hit := t.popup.hoverTargets[nodeRef(object)]; hit != nil {
			return hit, nil
		}
	}
	return t.hoverTargets[nodeRef(object)], nil
}

func (w *Window) HeldButtons() (uint32, error) {
	if e := w.check(); e != nil {
		return 0, e
	}
	var bits C.int
	var fail C.x5_win_error
	if C.x5_held_buttons(w.native, &bits, &fail) == 0 {
		return 0, errors.New(C.GoString(&fail.text[0]))
	}
	return uint32(bits), nil
}

func (w *Window) Modifiers() (alt, ctrl, shift bool, err error) {
	if err = w.check(); err != nil {
		return
	}
	var a, c, h C.int
	var f C.x5_win_error
	if C.x5_held_modifiers(w.native, &a, &c, &h, &f) == 0 {
		err = errors.New(C.GoString(&f.text[0]))
		return
	}
	return a != 0, c != 0, h != 0, nil
}

func (w *Window) refreshCursor() error {
	w.cursorAfterLayout = w.input != nil
	return w.applyCursorRefresh(false)
}

func (w *Window) applyCursorRefresh(afterLayout bool) error {
	if !w.cursorAfterLayout {
		return nil
	}
	buttons, err := w.HeldButtons()
	if err != nil || buttons != 0 {
		return err
	}
	var failure C.x5_win_error
	var ok C.int
	callErr := w.withNativeCall(func() { ok = C.x5_refresh_cursor(w.native, &failure) })
	if ok == 0 {
		return errors.Join(errors.New(C.GoString(&failure.text[0])), callErr)
	}
	if afterLayout {
		w.cursorAfterLayout = false
	}
	return callErr
}
