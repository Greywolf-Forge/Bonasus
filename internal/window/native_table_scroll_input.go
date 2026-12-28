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
	"slices"
	"time"
	"unsafe"

	"bonasusx5/internal/gfc"
)

type nativeTableScrollShape struct {
	root, scroll, content, bar, middle, grip uint64
	rect                                     [4]float32
	geometry                                 gfc.ScrollGeometry
	rows, pitch                              int32
}

func (b *nativeTableScroll) live() bool {
	d := b.table
	return d != nil && !d.retired && !d.released && d.view != nil && d.scrollPresentation == b
}

func (b *nativeTableScroll) enabled() bool {
	return b.live() && b.input && b.ready && b.visible && !b.table.view.widget.Disabled &&
		!b.table.view.dirty && !b.table.view.refreshing && b.geometry.Maximum > 0
}

func (b *nativeTableScroll) inputShape() (nativeTableScrollShape, error) {
	if err := b.table.view.scrollState.current(); err != nil {
		return nativeTableScrollShape{}, err
	}
	d, v := b.table, b.table.view
	s := b.scene()
	shape := nativeTableScrollShape{root: d.rootID, scroll: v.scrollID, content: v.contentID, bar: b.barID,
		middle: uint64(s.integer(b.middle.node, "get_instance_id")), rect: s.observedRect(s.objectByID(b.barID)),
		geometry: b.geometry, rows: v.widget.Table.Rows, pitch: int32(v.geometry.rowHeight)}
	if b.middle.grip != nil {
		shape.grip = uint64(s.integer(b.middle.grip, "get_instance_id"))
	}
	return shape, s.err
}

func (b *nativeTableScroll) capture(shape nativeTableScrollShape, page bool) (bool, error) {
	if !b.live() || !b.input {
		return false, nil
	}
	if err := b.table.view.scrollState.current(); err != nil {
		return false, err
	}
	v := b.table.view
	if v.widget.Disabled || !b.visible {
		return false, nil
	}
	if v.dirty || v.refreshing || !b.ready {

		return page, nil
	}
	if b.geometry.Maximum <= 0 {
		return false, nil
	}
	now, err := b.inputShape()
	if err != nil {
		return false, err
	}
	if page {

		now.rect[3] = shape.rect[3]
		now.geometry = shape.geometry
		now.grip = shape.grip
	}
	return now == shape, nil
}

func (d *nativeTable) dropScrollCapture() {
	w := d.window
	if p := w.staticArrowPress; p != nil && p.table != nil && p.table.table == d {
		w.staticArrowPress = nil
	}
	if p := w.staticScrollPress; p != nil && p.table != nil && p.table.table == d {
		w.staticScrollPress = nil
	}
}

func (d *nativeTable) BindScrollInput() (err error) {
	if _, err = d.current(); err != nil {
		return err
	}
	b := d.scrollPresentation
	if b == nil || d.view.scrollState == nil || !b.ready || d.view.dirty || d.view.refreshing || b.input {
		return errors.New("native Table Scroll input needs one settled source command binding")
	}
	for _, arrow := range b.metrics.BarArrows[1] {
		if arrow.Repeat == 0 {
			return errors.New("Scroll arrow Repeat0 requires global timer-owner ordering")
		}
	}
	var hold gfc.ScrollPageHold
	m := b.metrics.BarMiddle[1]
	if err = hold.Begin(0, m.First, m.Repeat, m.RepeatAfterFirst); err != nil {
		return err
	}
	st := d.view.scrollState
	b.input, b.hoverSide = true, -1
	b.inputNodes = make(map[uint64]cgo.Handle)
	defer func() {
		if err != nil {
			d.fail(err)
			err = errors.Join(d.err, d.Close())
		}
	}()
	if err = d.window.ensureControlPointer(); err != nil {
		return err
	}
	if !b.live() {
		return nil
	}
	return st.effects(func(s *scene) error {
		if err := b.bindPointer(s, s.objectByID(d.rootID), 0); err != nil {
			return err
		}
		for end, arrow := range b.arrows {
			s.set(arrow.node, "set_mouse_filter", 0)
			if err := b.bindPointer(s, arrow.node, 1+end); err != nil {
				return err
			}
		}
		s.set(b.middle.node, "set_mouse_filter", 0)
		if err := b.bindPointer(s, b.middle.node, 3); err != nil {
			return err
		}
		return b.bindGripInput(s)
	})
}

func (b *nativeTableScroll) bindPointer(s *scene, node nodeRef, kind int) error {
	if !s.checkNativeGuard() {
		return s.err
	}
	id := uint64(s.integer(node, "get_instance_id"))
	if s.err != nil || id == 0 {
		return errors.Join(s.err, errors.New("source Scroll input lost receiver"))
	}
	if _, exists := b.inputNodes[id]; exists {
		return nil
	}
	h := cgo.NewHandle(func(event GroundEvent) {
		if !b.live() {
			return
		}
		if err := b.pointer(id, kind, event); err != nil {
			b.table.fail(err)
		}
	})
	b.inputNodes[id] = h
	b.table.owner().keepSignal(h)
	var failure C.x5_win_error
	var ok C.int
	err := s.w.withNativeCall(func() { ok = C.x5_control_local_pointer(s.w.native, unsafe.Pointer(node), C.uintptr_t(h), &failure) })
	if ok == 0 {
		err = errors.Join(err, errors.New(C.GoString(&failure.text[0])))
	}
	if err != nil {
		return err
	}
	s.checkNativeGuard()
	return s.err
}

func (b *nativeTableScroll) bindGripInput(s *scene) error {
	if !b.input || b.middle.grip == nil {
		return s.err
	}
	if !s.checkNativeGuard() {
		return s.err
	}
	s.set(b.middle.grip, "set_mouse_filter", 0)
	return b.bindPointer(s, b.middle.grip, 4)
}

func (b *nativeTableScroll) forgetInputNodes(removed map[uint64]bool) {
	if b.table.released {
		return
	}
	for id, h := range b.inputNodes {
		if !removed[id] {
			continue
		}
		b.table.bindings = slices.DeleteFunc(b.table.bindings, func(other cgo.Handle) bool { return other == h })
		h.Delete()
		delete(b.inputNodes, id)
	}
}

func tableBarCommand(command uint32) uint32 {
	return map[uint32]uint32{1: 5, 2: 6, 3: 9, 4: 10, 7: 1, 8: 2}[command]
}

func (b *nativeTableScroll) command(command, count uint32) error {
	if !b.live() {
		return nil
	}
	st := b.table.view.scrollState
	if st == nil || !b.ready || b.table.view.dirty || b.table.view.refreshing {
		return errors.New("source Scroll command requires settled actual Table layout")
	}
	r := b.rangeState
	changed, err := r.Command(command, count, 1, st.rows.Client)
	if err != nil || !changed {
		return err
	}
	tableCommand := tableBarCommand(command)
	out, err := st.rows.Command(st.position, tableCommand, st.profile.WheelRows)
	if err != nil {
		return err
	}
	if out.SyncRange {
		if err = r.SetValue(out.Position.Offset); err != nil {
			return err
		}
	}
	return st.publishRange(r, out.Position)
}

func (b *nativeTableScroll) side(point int32) int {
	if point < b.rangeState.Pixel {
		return 0
	}
	if point >= b.rangeState.Pixel+b.geometry.Grip {
		return 1
	}
	return -1
}

func (b *nativeTableScroll) scrollHover(inside bool, point int32) {
	p := b.table.window.staticScrollPress
	page := p != nil && p.table == b && p.drag == nil
	if !inside {
		b.hoverSide = -1
	} else if !b.inside || !page {
		b.hoverSide = b.side(point)
	}
	b.inside = inside
}

func (b *nativeTableScroll) pageMotionEligible(p *staticEditScrollPress) bool {
	q := p.point + b.metrics.BarMiddle[1].Inset[0]
	if q < 0 || q > b.geometry.Track || p.cross < 0 || p.cross >= b.metrics.Scroll[0] {
		return false
	}
	return b.side(q) == map[bool]int{false: 0, true: 1}[p.forward]
}
func (b *nativeTableScroll) pageTickEligible(p *staticEditScrollPress) bool {
	if p.forward {
		return p.point >= b.rangeState.Pixel+b.geometry.Grip
	}
	return p.point < b.rangeState.Pixel
}

func (b *nativeTableScroll) pointer(id uint64, kind int, event GroundEvent) error {
	d, w := b.table, b.table.window
	st := d.view.scrollState
	wheel := event.Pressed && (event.Button == 4 || event.Button == 5)
	if kind == 0 && event.Motion && d.childFocus != nil {
		return d.childFocus.motion(event.X, event.Y)
	}
	if kind == 0 && !wheel {
		return nil
	}
	if event.Motion {
		if kind < 3 {
			return nil
		}
		point, _, err := scrollPoint(1, event.X, event.Y)
		if err != nil {
			return err
		}
		if kind == 4 {
			point += b.rangeState.Pixel
		}
		b.scrollHover(true, point)
		return nil
	}
	if !wheel && event.Button != 1 {
		return nil
	}

	if err := st.effects(func(s *scene) error { s.set(s.objectByID(id), "accept_event"); return s.err }); err != nil {
		return err
	}
	if !b.live() || !event.Pressed {
		return nil
	}
	if !wheel {
		w.staticArrowPress, w.staticScrollPress, w.staticLinkPress = nil, nil, nil
	}
	if !b.enabled() {
		return nil
	}
	s := b.scene()
	active, err := s.buttonWindowActive(s.objectByID(d.rootID))
	if err != nil || !active {
		return err
	}
	if wheel {
		var held C.int
		var failure C.x5_win_error
		if C.x5_held_buttons(w.native, &held, &failure) == 0 {
			return errors.New(C.GoString(&failure.text[0]))
		}
		if held&1 != 0 {
			return nil
		}
		if kind == 0 {
			cmd := uint32(1)
			if event.Button == 5 {
				cmd = 2
			}
			return d.ScrollCommand(cmd)
		}
		cmd := uint32(7)
		if event.Button == 5 {
			cmd = 8
		}
		return b.command(cmd, b.metrics.BarBlockLineCount[1])
	}
	shape, err := b.inputShape()
	if err != nil {
		return err
	}
	point, cross, err := scrollPoint(1, event.X, event.Y)
	if err != nil {
		return err
	}
	if cross < 0 || cross >= b.metrics.Scroll[0] {
		return nil
	}
	if kind == 1 || kind == 2 {
		end := kind - 1
		if point < 0 || point >= b.metrics.BarArrows[1][end].Preferred[1] {
			return nil
		}
		p := &staticEditArrowPress{table: b, tableShape: shape, axis: 1, end: end}
		w.staticArrowPress = p
		if err = b.command(uint32(1+end), 1); err != nil {
			return err
		}
		if _, err = w.staticArrowControl(); err != nil {
			return err
		}
		if w.staticArrowPress == p {
			delays := b.metrics.BarArrows[1][end]
			return p.hold.Begin(localMillis(time.Now()), delays.First, delays.Repeat)
		}
		return nil
	}
	if b.geometry.Travel <= 0 {
		return nil
	}
	extent := b.geometry.Track
	if kind == 4 {
		extent = b.geometry.Grip
	}
	if point < 0 || point >= extent {
		return nil
	}
	if kind == 4 {
		point += b.rangeState.Pixel
	}
	p := &staticEditScrollPress{table: b, tableShape: shape, axis: 1, point: point - b.metrics.BarMiddle[1].Inset[0], cross: cross}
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
			if !b.live() || w.staticScrollPress != p {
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
	delays := b.metrics.BarMiddle[1]
	if err = p.hold.Begin(localMillis(time.Now()), delays.First, delays.Repeat, delays.RepeatAfterFirst); err != nil {
		return err
	}
	w.staticScrollPress = p
	b.scrollHover(true, point)
	cmd := uint32(3)
	if p.forward {
		cmd = 4
	}
	if err = b.command(cmd, 1); err != nil {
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

func (b *nativeTableScroll) applyDrag(p *staticEditScrollPress) error {
	if !b.live() || b.table.window.staticScrollPress != p {
		return nil
	}
	return b.table.view.scrollState.fromRange(p.drag.Range, p.drag.TrackingValue)
}

func (b *nativeTableScroll) finish(p *staticEditScrollPress, cancel bool) (bool, error) {
	w := b.table.window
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
	if err != nil || !b.live() {
		return true, err
	}
	return true, b.table.view.scrollState.fromRange(r, r.Value)
}

func (b *nativeTableScroll) motion(p *staticEditScrollPress, x, y float32) (bool, error) {
	s := b.scene()
	rect := s.observedRect(b.middle.node)
	if s.err != nil {
		return true, s.err
	}
	point, cross, err := scrollPoint(1, x-rect[0], y-rect[1])
	if err != nil {
		return true, err
	}
	if p.drag != nil {
		changed, err := p.drag.Move(point)
		if err != nil {
			return true, err
		}
		if changed {
			return true, b.applyDrag(p)
		}
		return true, nil
	}
	p.point, p.cross = point-b.metrics.BarMiddle[1].Inset[0], cross
	p.pageActive = b.pageMotionEligible(p)
	var hover unsafe.Pointer
	var failure C.x5_win_error
	if C.x5_hover_control(s.w.native, unsafe.Pointer(s.objectByID(b.table.rootID)), &hover, &failure) == 0 {
		return true, errors.New(C.GoString(&failure.text[0]))
	}
	b.scrollHover(b.middle.ownsHover(nodeRef(hover)), point)
	return true, s.err
}
