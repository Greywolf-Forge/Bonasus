//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "scene.h"
*/
import "C"

import (
	"bonasusx5/internal/presentation"
	"errors"
	"image"
	"unsafe"
)

type WorldBackdrop struct {
	source        *Land
	host, display nodeRef
	port          nodeRef
	incarnation   uint32
	capture       worldBackdropCapture
	client        [2]int
	target        image.Point
}

func (b *WorldBackdrop) Apply(l *Land, incarnation uint32, interfaceOnly bool, settings presentation.FrozenBackground) error {
	if l == nil {
		return nil
	}
	if incarnation == 0 {
		return errors.New("frozen background target has no WORLD incarnation")
	}
	w := l.window
	if err := w.check(); err != nil {
		return err
	}
	target := settings.Raster(l.viewport[0], l.viewport[1])
	s := scene{w: w}
	sameTarget := interfaceOnly && b.incarnation == incarnation && b.client == l.viewport && b.target == target
	if b.source != nil && b.capture.armed && (b.source != l || !sameTarget) {
		return errors.New("cannot replace an armed frozen background before capture completion")
	}

	if old := b.source; sameTarget && old != nil && old != l && old.root == nil && old.window == w &&
		old.report.Player == l.report.Player && old.report.Team == l.report.Team &&
		old.report.Width == l.report.Width && old.report.Height == l.report.Height &&
		old.unitFrameIncarnation == incarnation && l.unitFrameIncarnation == incarnation &&
		b.capture.waiting() && b.capture.incarnation == incarnation {
		if err := l.checkSourceEarlyTeardown(); err != nil {
			return err
		}
		s.set(l.root, "set_visible", true)
		s.set(l.root, "reparent", b.port, false)
		if s.err != nil {
			return s.err
		}
		b.source, w.mappedLand = l, l
		return nil
	}
	w.mappedLand = l
	if b.source != nil && (!sameTarget || b.source != l && !b.capture.complete) {
		if err := b.Close(); err != nil {
			return err
		}
	}
	if !interfaceOnly || target == (image.Point{}) {
		s.set(l.root, "set_visible", !interfaceOnly)
		return s.err
	}
	if b.source != nil {

		if l != b.source {
			s.set(l.root, "set_visible", false)
		}
		return s.err
	}
	var host unsafe.Pointer
	var failure C.x5_win_error
	if C.x5_scene_parent(w.native, &host, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	display := s.add(nodeRef(host), "TextureRect")
	if s.err != nil {
		return s.err
	}
	s.set(nodeRef(host), "move_child", display, 0)
	s.set(display, "set_mouse_filter", 2)
	s.set(display, "set_expand_mode", 1)
	client := vec2{float32(l.viewport[0]), float32(l.viewport[1])}
	s.set(display, "set_size", client)
	port := s.add(display, "SubViewport")
	s.set(port, "set_update_mode", 0)
	s.set(port, "set_disable_3d", true)
	s.set(port, "set_size", vec2{float32(target.X), float32(target.Y)})
	s.set(port, "set_size_2d_override", client)
	s.set(port, "set_size_2d_override_stretch", true)
	s.copyProperty(port, "get_texture", display, "set_texture")
	s.set(l.root, "set_visible", true)
	s.set(l.root, "reparent", port, false)
	if s.err != nil {
		C.x5_scene_destroy(w.native, unsafe.Pointer(display))
		return s.err
	}
	*b = WorldBackdrop{source: l, incarnation: incarnation, host: nodeRef(host), display: display, port: port, client: l.viewport, target: target}
	return nil
}

func (b *WorldBackdrop) NeedsCapture(l *Land) bool {
	return b.source == l && l != nil && !b.capture.complete && !b.capture.waiting()
}
func (b *WorldBackdrop) WaitingCapture(l *Land) bool {
	return b.source == l && l != nil && b.capture.waiting()
}
func (b *WorldBackdrop) RequestCapture(l *Land, frame presentation.UnitFrame) error {
	if !b.NeedsCapture(l) {
		return errors.New("frozen background request has no current target")
	}
	return b.capture.request(frame, b.incarnation)
}
func (b *WorldBackdrop) DiscardCapture(l *Land, frame presentation.UnitFrame) {
	if b.source == l {
		b.capture.discard(frame)
	}
}

func (b *WorldBackdrop) ArmCapture(l *Land, frame presentation.UnitFrame) (bool, error) {
	if b.source != l || !b.capture.matches(frame) {
		return false, nil
	}
	if b.capture.armed {
		return true, nil
	}
	if err := l.window.check(); err != nil {
		return false, err
	}
	port := b.port
	s := scene{w: l.window}
	s.set(port, "set_update_mode", 1)
	if s.err != nil {
		return false, s.err
	}
	if b.source != l || b.port != port {
		return false, errors.New("frozen background target changed while arming")
	}
	if err := b.capture.arm(frame); err != nil {
		return false, err
	}
	return true, nil
}

func (b *WorldBackdrop) CompleteCapture(l *Land, frame presentation.UnitFrame) error {
	if l == nil || b.source != l {
		return errors.New("frozen background completion lost its source")
	}
	return b.capture.finish(frame)
}

func (b *WorldBackdrop) Close() error {
	if b.source == nil {
		return nil
	}
	w := b.source.window
	if err := w.check(); err != nil {
		return err
	}
	if err := b.source.checkSourceEarlyTeardown(); err != nil {
		return err
	}
	if b.source.root != nil {
		s := scene{w: w}
		s.set(b.source.root, "reparent", b.host, false)
		if s.err != nil {
			return s.err
		}
	}
	C.x5_scene_destroy(w.native, unsafe.Pointer(b.display))
	*b = WorldBackdrop{}
	return nil
}
