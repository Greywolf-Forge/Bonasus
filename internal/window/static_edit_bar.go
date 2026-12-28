//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "pointer.h"
*/
import "C"

import (
	"errors"
	"runtime/cgo"
	"unsafe"

	"bonasusx5/internal/gfc"
)

func (c *staticEdit) listenBarWheel(s *scene, axis int, bar nodeRef) error {
	h := cgo.NewHandle(func(event GroundEvent) {
		if !c.current() {
			return
		}
		view := c.liveScene()
		if c.arrowFence(&view, axis, bar, event) {
			if view.err != nil {
				c.fail(view.err)
			}
			return
		}
		c.barWheelEvent(&view, axis, bar, event)
	})
	c.keepSignal(h)
	var failure C.x5_win_error
	if C.x5_control_pointer(s.w.native, unsafe.Pointer(bar), C.uintptr_t(h), nil, 0, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	return nil
}

func (c *staticEdit) barWheelEvent(view *scene, axis int, receiver nodeRef, event GroundEvent) bool {
	if !event.Pressed || (event.Button != 4 && event.Button != 5) {
		return false
	}
	view.set(receiver, "accept_event")
	if view.err != nil {
		c.fail(view.err)
		return true
	}
	if c.inputError() != nil || c.widget.Disabled || c.state.Pending {
		return true
	}

	var held C.int
	var failure C.x5_win_error
	if C.x5_held_buttons(view.w.native, &held, &failure) == 0 {
		c.fail(errors.New(C.GoString(&failure.text[0])))
		return true
	}
	if held&1 != 0 {
		return true
	}
	delta := int32(1)
	if event.Button == 5 {
		delta = -1
	}
	offset, err := gfc.StaticEditBarWheel(c.state.Offset, c.state.Client, c.state.Content, axis, c.metrics.BarBlockLineCount[axis], delta)
	if err != nil {
		c.fail(err)
		return true
	}
	c.state.Offset = offset
	c.placeText(view)
	c.syncBars(view)
	if view.err != nil {
		c.fail(view.err)
	}
	return true
}
