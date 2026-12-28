//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "pointer.h"
#include "texture.h"
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gfc"
)

func (v *attachedSliderSkin) pointer(op int, px, py float32) (bool, error) {
	if op != 1 && op != 4 {
		return false, nil
	}
	s := v.owner.current()
	if s == nil {
		return true, nil
	}
	if op == 4 {
		return true, nil
	}
	w := s.w
	if s.integer(v.control.node, "is_editable") == 0 || s.integer(v.control.node, "is_visible_in_tree") == 0 {
		return true, s.err
	}
	if err := v.refresh(s); err != nil {
		return true, err
	}
	if !v.initialized || !v.available {
		return true, s.err
	}
	rect := s.observedRect(v.root)
	if s.err != nil {
		return true, s.err
	}
	x, y := int32(px-rect[0]), int32(py-rect[1])
	inside := func(r gfc.Rect) bool {
		return int64(x) >= int64(r.X) && int64(x) < int64(r.X)+int64(r.Width) &&
			int64(y) >= int64(r.Y) && int64(y) < int64(r.Y)+int64(r.Height)
	}
	bounds, err := v.pointerBounds()
	if err != nil {
		return true, err
	}
	if !inside(bounds) {
		return true, nil
	}
	raw, anchor := v.model.Press(v.raw, x, y)
	var frame *gfc.Frame
	if s.tree != nil {
		frame = s.tree.frame
	}
	w.sliderPointer = sliderPointer{attached: v, frame: frame, anchor: anchor}
	s.set(v.control.node, "grab_focus")
	if err := v.publishPixel(s, raw); err != nil {
		w.sliderPointer = sliderPointer{}
		return true, err
	}
	return true, v.paint(s)
}

func (v *attachedSliderSkin) publishPixel(s *scene, raw int32) error {
	v.raw = raw
	if next := v.model.Stop(raw); next != v.control.shown {

		v.publishing = true
		s.set(v.control.node, "set_value", float64(v.control.position(next)))
		v.publishing = false
	}
	var inputError error
	if s.tree != nil {
		inputError = s.tree.inputError
	}
	return errors.Join(s.err, inputError)
}

func (w *Window) attachedSliderCapture() (*scene, error) {
	p := &w.sliderPointer
	if p.attached == nil {
		return nil, nil
	}
	s := p.attached.owner.current()
	if s == nil || s.w != w || s.tree != nil && !s.tree.frame.SameOwner(p.frame) {
		*p = sliderPointer{}
		return nil, nil
	}
	if !s.checkNativeGuard() {
		*p = sliderPointer{}
		return nil, s.err
	}
	var active C.int
	var fail C.x5_win_error
	if C.x5_button_window_focus(w.native, unsafe.Pointer(p.attached.owner.root(s)), &active, &fail) == 0 {
		*p = sliderPointer{}
		return nil, errors.New(C.GoString(&fail.text[0]))
	}
	if active == 0 || s.integer(p.attached.control.node, "is_editable") == 0 ||
		s.integer(p.attached.control.node, "is_visible_in_tree") == 0 || s.err != nil {
		*p = sliderPointer{}
		return nil, s.err
	}
	return s, nil
}

func (w *Window) attachedSliderPointer(op int, px, py float32) (bool, error) {
	if w.sliderPointer.attached == nil {
		return false, nil
	}
	s, err := w.attachedSliderCapture()
	if err != nil || s == nil {
		return false, err
	}
	if op != 2 && op != 3 {
		return false, nil
	}
	p := &w.sliderPointer
	v := p.attached
	if err := v.refresh(s); err != nil {
		*p = sliderPointer{}
		return true, err
	}
	if !v.available {
		return true, nil
	}
	rect := s.observedRect(v.root)
	if s.err != nil {
		*p = sliderPointer{}
		return true, s.err
	}
	axis := int32(px - rect[0])
	if v.model.Vertical {
		axis = int32(py - rect[1])
	}
	raw := v.model.Drag(p.anchor, axis)
	if op == 3 {
		*p = sliderPointer{}
	}
	if err := v.publishPixel(s, raw); err != nil {
		*p = sliderPointer{}
		return true, err
	}
	return true, v.paint(s)
}

func (v *attachedSliderSkin) pointerBounds() (gfc.Rect, error) {
	var children *gfc.SliderItemLayout
	if v.items != nil {
		children = &v.items.layout
	}
	return v.model.PointerBounds(v.raw, children)
}
