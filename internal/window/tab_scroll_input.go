//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "pointer.h"
#include "texture.h"
*/
import "C"

import (
	"errors"
	"runtime/cgo"
	"time"
	"unsafe"

	"bonasusx5/internal/gfc"
)

type tabScrollShape struct {
	viewport, content, bar, hit, middle, grip uint64
	rect                                      [4]float32
	geometry                                  gfc.ScrollGeometry
	extent                                    [2]int32
}

func (c *tabScrollClient) bindPointer(s *scene, node nodeRef, b *tabScrollBar) error {
	var h cgo.Handle
	if c.popup != nil {
		h = c.popup.scrollHandle
	} else {
		h = cgo.NewHandle(func(event GroundEvent) {
			t := c.current()
			if t == nil {
				return
			}
			if err := c.pointer(node, b, event); err != nil {
				t.inputError = errors.Join(t.inputError, err)
			}
		})

		s.tree.textSignals = append(s.tree.textSignals, h)
	}
	var fail C.x5_win_error
	var ok C.int
	err := s.w.withNativeCall(func() { ok = C.x5_control_local_pointer(s.w.native, unsafe.Pointer(node), C.uintptr_t(h), &fail) })
	if ok == 0 {
		err = errors.Join(err, errors.New(C.GoString(&fail.text[0])))
	}
	return errors.Join(s.err, err)
}

func (b *tabScrollBar) enabled() bool {
	c := b.client
	return c.current() != nil && c.ready && c.validated && !c.dirty && b.ready && b.visible && b.geometry.Maximum > 0
}

func (b *tabScrollBar) inputShape() (tabScrollShape, error) {
	c := b.client
	s := c.scene()
	if !s.checkNativeGuard() {
		return tabScrollShape{}, s.err
	}
	shape := tabScrollShape{
		viewport: uint64(s.integer(c.owner.viewport, "get_instance_id")),
		content:  uint64(s.integer(c.owner.content, "get_instance_id")),
		bar:      uint64(s.integer(c.bars[b.axis], "get_instance_id")),
		hit:      uint64(s.integer(b.hit, "get_instance_id")),
		middle:   uint64(s.integer(b.middle.node, "get_instance_id")),
		rect:     s.observedRect(c.bars[b.axis]), geometry: b.geometry, extent: c.owner.extent,
	}
	if b.middle.grip != nil {
		shape.grip = uint64(s.integer(b.middle.grip, "get_instance_id"))
	}
	return shape, s.err
}

func (b *tabScrollBar) capture(shape tabScrollShape, page bool) (bool, error) {
	c := b.client
	if c.current() == nil {
		return false, nil
	}
	if err := c.check(); err != nil {
		return false, err
	}
	s := c.scene()
	if s.integer(c.owner.viewport, "is_visible_in_tree") == 0 {
		return false, s.err
	}
	if ![2]bool{c.presence.Horizontal, c.presence.Vertical}[b.axis] {
		return false, nil
	}
	if c.dirty || !c.validated || !b.ready {
		return page, s.err
	}
	if b.geometry.Maximum <= 0 {
		return false, nil
	}
	now, err := b.inputShape()
	if err != nil {
		return false, err
	}
	if page {
		now.rect[2+b.axis] = shape.rect[2+b.axis]
		now.geometry = shape.geometry
		now.grip = shape.grip
	}
	return now == shape, nil
}

func (b *tabScrollBar) command(command, count uint32) error {
	c := b.client
	if !b.enabled() {
		return nil
	}
	r := b.rangeState
	if c.popup != nil {
		return b.rowCommand(command, count, int32(c.popup.rowHeight()), c.client[b.axis])
	}
	if c.treeRange != nil {
		return b.treeCommand(command, count)
	}
	changed, err := r.Command(command, count, 1, c.client[b.axis])
	if err != nil || !changed {
		return err
	}
	if c.list != nil {
		return c.list.command(command, r)
	}
	next, err := gfc.ScrollPixelCommand(c.offset, c.client, c.owner.extent, b.axis, command, count)
	if err != nil {
		return err
	}

	if err = r.SetValue(next[b.axis]); err != nil {
		return err
	}
	b.rangeState = r
	return c.publishOffset(next)
}

func (c *tabScrollClient) wheel(forward, ctrl bool) error {
	axis := 1
	x, y := c.presence.Horizontal, c.presence.Vertical
	if c.metrics.Hidden[0] {
		x = c.owner.extent[0] > c.client[0]
	}
	if c.metrics.Hidden[1] {
		y = c.owner.extent[1] > c.client[1]
	}
	if x && c.owner.extent[0] > c.client[0] && (!y || ctrl) {
		axis = 0
	}
	b := c.presentation[axis]
	if !c.metrics.Hidden[axis] && (b == nil || !b.enabled()) {
		return nil
	}
	command := uint32(7)
	if forward {
		command = 8
	}
	if c.list != nil {
		return c.list.command(command, b.rangeState)
	}

	next, err := gfc.ScrollPixelCommand(c.offset, c.client, c.owner.extent, axis, command, 1)
	if err != nil {
		return err
	}
	if c.metrics.Hidden[axis] {
		return c.publishOffset(next)
	}
	r := b.rangeState
	if err = r.SetValue(next[axis]); err != nil {
		return err
	}
	b.rangeState = r
	return c.publishOffset(next)
}

func (b *tabScrollBar) side(point int32) int {
	if point < b.rangeState.Pixel {
		return 0
	}
	if point >= b.rangeState.Pixel+b.geometry.Grip {
		return 1
	}
	return -1
}

func (b *tabScrollBar) scrollHover(inside bool, point int32) {
	p := b.client.window.staticScrollPress
	page := p != nil && p.panel == b && p.drag == nil
	if !inside {
		b.hoverSide = -1
	} else if !b.inside || !page {
		b.hoverSide = b.side(point)
	}
	b.inside = inside
}

func (b *tabScrollBar) pageMotionEligible(p *staticEditScrollPress) bool {
	q := p.point + b.client.metrics.Bars.BarMiddle[b.axis].Inset[0]
	if q < 0 || q > b.geometry.Track || p.cross < 0 || p.cross >= b.client.metrics.Bars.Scroll[1-b.axis] {
		return false
	}
	want := 0
	if p.forward {
		want = 1
	}
	return b.side(q) == want
}

func (b *tabScrollBar) heldPage(p *staticEditScrollPress) error {
	if !p.pageActive {
		return nil
	}
	eligible := p.point < b.rangeState.Pixel
	if p.forward {
		eligible = p.point >= b.rangeState.Pixel+b.geometry.Grip
	}
	if !eligible {
		p.pageActive = false
		return nil
	}
	command := uint32(3)
	if p.forward {
		command = 4
	}
	return b.command(command, 1)
}

func (c *tabScrollClient) pointer(node nodeRef, b *tabScrollBar, event GroundEvent) error {
	if event.Motion {
		if b != nil {
			point, cross, err := scrollPoint(b.axis, event.X, event.Y)
			if err != nil {
				return err
			}
			kind := b.hitPart(point, cross)
			b.scrollHover(kind == 3 || kind == 4, point-b.geometry.Start)
		}
		return nil
	}
	wheel := event.Pressed && (event.Button == 4 || event.Button == 5)
	if b == nil && !wheel {
		return nil
	}
	s := c.scene()
	if !s.checkNativeGuard() {
		return s.err
	}
	s.set(node, "accept_event")
	if s.err != nil || !event.Pressed {
		return s.err
	}
	if !wheel && event.Button != 1 {
		return nil
	}
	w := c.window
	if !wheel {
		w.staticArrowPress, w.staticScrollPress, w.staticLinkPress = nil, nil, nil
	}
	active, err := s.buttonWindowActive(c.owner.viewport)
	if err != nil || !active {
		return err
	}
	if wheel {
		var held C.int
		var fail C.x5_win_error
		if C.x5_held_buttons(w.native, &held, &fail) == 0 {
			return errors.New(C.GoString(&fail.text[0]))
		}
		if held&1 != 0 {
			return nil
		}
		if b == nil {
			return c.wheel(event.Button == 5, event.Ctrl)
		}
		command := uint32(7)
		if event.Button == 5 {
			command = 8
		}
		return b.command(command, c.metrics.Bars.BarBlockLineCount[b.axis])
	}
	if !b.enabled() {
		return nil
	}
	shape, err := b.inputShape()
	if err != nil {
		return err
	}
	point, cross, err := scrollPoint(b.axis, event.X, event.Y)
	if err != nil {
		return err
	}
	kind := b.hitPart(point, cross)
	if controlInputTraceEnabled {
		observeControlInput("scroll-press", map[string]any{"Axis": b.axis, "Part": kind, "Point": point, "Cross": cross, "Geometry": b.geometry, "Value": b.rangeState})
	}
	if kind == 1 || kind == 2 {
		end := kind - 1
		p := &staticEditArrowPress{panel: b, panelShape: shape, axis: b.axis, end: end}
		w.staticArrowPress = p
		if err = b.command(uint32(1+end), 1); err != nil {
			return err
		}
		if _, err = w.staticArrowControl(); err != nil {
			return err
		}
		if w.staticArrowPress == p {
			delays := c.metrics.Bars.BarArrows[b.axis][end]
			return p.hold.Begin(localMillis(time.Now()), delays.First, delays.Repeat)
		}
		return nil
	}
	if kind < 3 || b.geometry.Travel <= 0 {
		return nil
	}
	point -= b.geometry.Start
	p := &staticEditScrollPress{panel: b, panelShape: shape, axis: b.axis,
		point: point - c.metrics.Bars.BarMiddle[b.axis].Inset[0], cross: cross}
	if kind == 4 {
		drag, err := gfc.BeginScrollDrag(b.rangeState, point)
		if err != nil {
			return err
		}
		p.drag = &drag
		w.staticScrollPress = p
		for range 2 {
			if err = b.applyDrag(p); err != nil {
				return err
			}
			if c.current() == nil || w.staticScrollPress != p {
				break
			}
		}
		return nil
	}
	side := b.side(point)
	if side < 0 {
		return nil
	}
	p.forward, p.pageActive = side == 1, true
	delays := c.metrics.Bars.BarMiddle[b.axis]
	if err = p.hold.Begin(localMillis(time.Now()), delays.First, delays.Repeat, delays.RepeatAfterFirst); err != nil {
		return err
	}
	w.staticScrollPress = p
	b.scrollHover(true, point)
	command := uint32(3)
	if p.forward {
		command = 4
	}
	if err = b.command(command, 1); err != nil {
		return err
	}
	if _, err = w.staticScrollControl(); err != nil {
		return err
	}
	if w.staticScrollPress == p {
		return p.hold.Begin(localMillis(time.Now()), delays.First, delays.Repeat, delays.RepeatAfterFirst)
	}
	return nil
}

func (b *tabScrollBar) applyDrag(p *staticEditScrollPress) error {
	c := b.client
	if c.current() == nil || c.window.staticScrollPress != p {
		return nil
	}
	if c.list != nil {
		return c.list.track(p.drag.Range, p.drag.TrackingValue)
	}
	next := c.offset
	next[b.axis] = p.drag.TrackingValue
	b.rangeState = p.drag.Range
	return c.publishOffset(next)
}

func (b *tabScrollBar) finish(p *staticEditScrollPress, cancel bool) (bool, error) {
	c, w := b.client, b.client.window
	if p.drag == nil {
		w.staticScrollPress = nil
		return true, nil
	}
	if cancel {
		w.staticScrollPress = nil
	}
	var r gfc.ScrollRange
	var err error
	if cancel {
		r, err = p.drag.Cancel()
	} else {
		r, err = p.drag.Release()
	}
	w.staticScrollPress = nil
	if err != nil || c.current() == nil {
		return true, err
	}
	if c.list != nil {
		return true, c.list.track(r, r.Value)
	}
	next := c.offset
	next[b.axis] = r.Value
	b.rangeState = r
	return true, c.publishOffset(next)
}

func (b *tabScrollBar) motion(p *staticEditScrollPress, x, y float32) (bool, error) {
	c := b.client
	s := c.scene()
	rect := s.observedRect(b.middle.node)
	if c.popup != nil {
		local := s.vector2(b.middle.node, "get_local_mouse_position")
		x, y = rect[0]+local.X, rect[1]+local.Y
	}
	if s.err != nil {
		return true, s.err
	}
	point, cross, err := scrollPoint(b.axis, x-rect[0], y-rect[1])
	if err != nil {
		return true, err
	}
	if p.drag != nil {
		changed, err := p.drag.Move(point)
		if controlInputTraceEnabled {
			observeControlInput("scroll-drag", map[string]any{"Axis": b.axis, "Point": point, "Cross": cross, "Changed": changed, "Pixel": p.drag.TrackingPixel, "Value": p.drag.TrackingValue})
		}
		if err != nil {
			return true, err
		}
		if changed {
			return true, b.applyDrag(p)
		}
		return true, nil
	}
	p.point, p.cross = point-c.metrics.Bars.BarMiddle[b.axis].Inset[0], cross
	p.pageActive = b.pageMotionEligible(p)
	var hover unsafe.Pointer
	var fail C.x5_win_error
	if C.x5_hover_control(c.window.native, unsafe.Pointer(c.owner.viewport), &hover, &fail) == 0 {
		return true, errors.New(C.GoString(&fail.text[0]))
	}
	kind := b.hitPart(point+b.geometry.Start, cross)
	b.scrollHover(nodeRef(hover) == b.hit && (kind == 3 || kind == 4), point)
	return true, s.err
}

func (b *tabScrollBar) hitPart(point, cross int32) int {
	c, axis := b.client, b.axis
	if point < 0 || point >= c.client[axis] || cross < 0 || cross >= c.metrics.Bars.Scroll[1-axis] {
		return 0
	}
	if point < c.metrics.Bars.BarArrows[axis][0].Preferred[axis] {
		return 1
	}
	if point >= c.client[axis]-c.metrics.Bars.BarArrows[axis][1].Preferred[axis] {
		return 2
	}
	q := point - b.geometry.Start
	if b.geometry.GripPresent && q >= b.rangeState.Pixel && q < b.rangeState.Pixel+b.geometry.Grip {
		return 4
	}
	if q >= 0 && q < b.geometry.Track {
		return 3
	}
	return 0
}
