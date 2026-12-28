//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "pointer.h"
#include "texture.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"fmt"
	"runtime/cgo"
	"slices"
	"time"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type staticEditArrow struct {
	node nodeRef
	skin sliderSkin
}

type staticEditArrowPress struct {
	panel      *tabScrollBar
	panelShape tabScrollShape
	table      *nativeTableScroll
	tableShape nativeTableScrollShape
	input      staticEditReceipt
	key        staticEditTarget
	shape      staticEditShape
	validated  staticEditVersion
	axis, end  int
	hold       gfc.ScrollArrowHold
}

func (c *staticEdit) cancelArrowPress() {
	w := c.window
	if c.current() && w.staticArrowPress != nil && w.staticArrowPress.key == c.target() {
		w.staticArrowPress = nil
	}
}

func (c *staticEdit) barVisible(axis int) bool {
	if axis == 0 {
		return c.state.Bars.Horizontal
	}
	return c.state.Bars.Vertical
}

func (c *staticEdit) arrowRect(axis, end int) gfc.Rect {
	length := c.metrics.BarArrows[axis][end].Preferred[axis]
	start := int32(0)
	if end == 1 {
		start = c.state.Client[axis] - length
	}
	if axis == 0 {
		return gfc.Rect{X: start, Width: length, Height: c.metrics.Scroll[1]}
	}
	return gfc.Rect{Y: start, Width: c.metrics.Scroll[0], Height: length}
}

func (c *staticEdit) arrowFence(s *scene, axis int, bar nodeRef, event GroundEvent) bool {
	if event.Motion || event.Button != 1 || !event.Pressed {
		return false
	}
	if err := c.checkArrowBar(s, axis); err != nil {

		s.set(bar, "accept_event")
		c.fail(err)
		return true
	}
	for end := range 2 {
		r := c.arrowRect(axis, end)
		if event.X >= float32(r.X) && event.Y >= float32(r.Y) && event.X < float32(r.X+r.Width) && event.Y < float32(r.Y+r.Height) {
			s.set(bar, "accept_event")
			return true
		}
	}
	return false
}

func (c *staticEdit) syncBarArrows(s *scene, axis int) {
	if !c.barVisible(axis) || s.err != nil {
		return
	}
	a, b := c.metrics.BarArrows[axis][0].Preferred[axis], c.metrics.BarArrows[axis][1].Preferred[axis]
	if a <= 0 || b <= 0 || int64(a)+int64(b) >= int64(c.state.Client[axis]) {
		s.err = fmt.Errorf("StaticEdit arrow layout needs positive nonoverlapping ends and a middle")
		return
	}
	for end := range 2 {
		r := c.arrowRect(axis, end)
		arrow := c.arrows[axis][end]
		if arrow == nil {
			arrow = &staticEditArrow{node: s.add(c.bar[axis], "Control")}
			if !s.checkNativeGuard() {
				return
			}
			c.arrows[axis][end] = arrow
			s.set(arrow.node, "set_mouse_filter", 0)
			s.set(arrow.node, "set_focus_mode", 0)
			arrow.skin = s.staticArrowSkin(arrow.node, gfc.Rect{Width: r.Width, Height: r.Height}, c.metrics.BarArrows[axis][end].Style, c.paintReport())
			arrow.skin.show(s, "Default")
			if s.err == nil {
				s.err = c.installArrowInput(s, axis, end, arrow.node)
			}
		}
		s.place(arrow.node, r)
	}
	if s.err == nil {
		s.err = c.checkArrowBar(s, axis)
	}
}

func (s *scene) staticArrowSkin(parent nodeRef, rect gfc.Rect, style theme.Style, report *SceneReport) sliderSkin {
	out := sliderSkin{state: map[string]nodeRef{}}
	backgrounds, err := style.ButtonBackgrounds()
	if err != nil {
		s.err = err
		return out
	}
	var materials [][]theme.PanelLayer
	var nodes []nodeRef
	for _, state := range []string{"Default", "Rollover", "Press", "Disable", "Winoff", "WinoffDisable"} {
		layers, err := backgrounds.Resolve(state, state == "Rollover")
		if err != nil {
			s.err = err
			return out
		}
		i := slices.IndexFunc(materials, func(v []theme.PanelLayer) bool { return slices.Equal(v, layers) })
		if i < 0 {
			plan, why, err := s.planLayers(layers, int(rect.Width), int(rect.Height), 0)
			if err == nil && why != "" {
				err = fmt.Errorf("Scroll arrow %s: %s", state, why)
			}
			if err != nil {
				s.err = err
				return out
			}
			node, err := s.paintLayers(parent, plan, report)
			if err != nil {
				s.err = err
				return out
			}
			s.place(node, rect)
			s.set(node, "set_visible", false)
			i = len(nodes)
			nodes, materials = append(nodes, node), append(materials, layers)
		}
		out.state[state] = nodes[i]
	}
	return out
}

func (c *staticEdit) installArrowInput(s *scene, axis, end int, node nodeRef) error {
	h := cgo.NewHandle(func(event GroundEvent) {
		if !c.current() {
			return
		}
		view := c.liveScene()
		if c.barWheelEvent(&view, axis, node, event) {
			return
		}
		if event.Motion || event.Button != 1 {
			return
		}

		view.set(node, "accept_event")
		if view.err != nil {
			c.fail(view.err)
			return
		}
		if !event.Pressed {
			return
		}
		c.window.staticArrowPress = nil
		c.window.staticScrollPress = nil
		if c.inputError() != nil || c.state.Pending || !c.inputCurrent() {
			return
		}
		r := c.arrowRect(axis, end)
		if !(event.X >= 0 && event.Y >= 0 && event.X < float32(r.Width) && event.Y < float32(r.Height)) {
			return
		}
		var active C.int
		var focusError C.x5_win_error
		if C.x5_button_window_focus(view.w.native, unsafe.Pointer(c.hostRoot()), &active, &focusError) == 0 {
			c.fail(errors.New(C.GoString(&focusError.text[0])))
			return
		}
		if active == 0 {
			return
		}
		delays := c.metrics.BarArrows[axis][end]
		if delays.Repeat == 0 {
			c.fail(fmt.Errorf("Scroll arrow Repeat0 requires global timer-owner ordering"))
			return
		}
		if err := c.checkArrowBar(&view, axis); err != nil {
			c.fail(err)
			return
		}
		shape, err := c.layoutShape()
		if err != nil {
			c.fail(err)
			return
		}
		p := &staticEditArrowPress{input: c.receipt(), key: c.target(), shape: shape, validated: c.version(), axis: axis, end: end}
		w := c.window
		w.staticArrowPress = p
		if err = c.arrowStep(axis, end); err != nil {
			w.staticArrowPress = nil
			c.fail(err)
			return
		}

		if _, err = w.staticArrowControl(); err != nil {
			c.fail(err)
			return
		}
		if w.staticArrowPress == p {
			if err = p.hold.Begin(localMillis(time.Now()), delays.First, delays.Repeat); err != nil {
				w.staticArrowPress = nil
				c.fail(err)
			}
		}
	})
	c.keepSignal(h)
	var failure C.x5_win_error
	if C.x5_control_pointer(s.w.native, unsafe.Pointer(node), C.uintptr_t(h), nil, 0, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	return nil
}

func (c *staticEdit) arrowStep(axis, end int) error {
	offset, err := gfc.StaticEditArrowStep(c.state.Offset, c.state.Client, c.state.Content, axis, end == 1)
	if err != nil {
		return err
	}
	c.state.Offset = offset
	s := c.liveScene()
	c.placeText(&s)
	c.syncBars(&s)
	return c.inputResult(s.err)
}

func (w *Window) staticArrowControl() (*staticEdit, error) {
	p := w.staticArrowPress
	if p == nil {
		return nil, nil
	}
	if p.panel != nil {
		live, err := p.panel.capture(p.panelShape, false)
		if !live && w.staticArrowPress == p {
			w.staticArrowPress = nil
		}
		return nil, err
	}
	if p.table != nil {
		live, err := p.table.capture(p.tableShape, false)
		if !live && w.staticArrowPress == p {
			w.staticArrowPress = nil
		}
		return nil, err
	}
	c := w.staticEditReceiver(p.key)
	if c == nil || c.inputError() != nil || c.state.Pending || !c.barVisible(p.axis) || c.arrows[p.axis][p.end] == nil {
		w.staticArrowPress = nil
		return nil, nil
	}
	if p.validated != c.version() {
		if !c.accepts(p.input) {
			w.staticArrowPress = nil
			return nil, nil
		}
		p.validated = c.version()
	}
	view := c.liveScene()
	if err := c.checkArrowBar(&view, p.axis); err != nil {
		w.staticArrowPress = nil
		return nil, err
	}
	shape, err := c.layoutShape()
	if err != nil {
		return nil, err
	}
	if shape != p.shape {
		w.staticArrowPress = nil
		return nil, nil
	}
	return c, nil
}

func (w *Window) advanceStaticEditArrows(now time.Time) error {
	captured, err := w.staticArrowControl()
	if err != nil {
		return err
	}
	controls := w.currentStaticEdits()
	var receiver nodeRef
	for _, c := range controls {
		if !c.current() {
			continue
		}
		for axis := range 2 {
			if c.barVisible(axis) && c.arrows[axis][0] != nil {
				receiver = c.hostRoot()
				break
			}
		}
		if receiver != nil {
			break
		}
	}
	if receiver == nil {
		for _, d := range w.nativeTables {
			if b := d.scrollPresentation; b != nil && b.live() && b.input {
				s := scene{w: w}
				receiver = s.objectByID(d.rootID)
				if s.err != nil {
					return s.err
				}
				if receiver != nil {
					break
				}
			}
		}
	}
	if receiver == nil {
		for _, b := range w.currentTabScrollBars() {
			if err := b.client.check(); err != nil {
				return err
			}
			receiver = b.client.owner.viewport
			break
		}
	}
	if popups := w.livePopupBars(); len(popups) > 0 {
		c := popups[len(popups)-1]
		if err := c.check(); err != nil {
			return err
		}
		receiver = c.owner.viewport
	}
	if receiver == nil {
		return nil
	}

	var active, held C.int
	var hover unsafe.Pointer
	var failure C.x5_win_error
	if C.x5_button_window_focus(w.native, unsafe.Pointer(receiver), &active, &failure) == 0 ||
		C.x5_hover_control(w.native, unsafe.Pointer(receiver), &hover, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	if w.staticArrowPress != nil || w.staticScrollPress != nil {
		if C.x5_held_buttons(w.native, &held, &failure) == 0 {
			return errors.New(C.GoString(&failure.text[0]))
		}
		if active == 0 || held&1 == 0 {
			w.staticArrowPress = nil
			captured = nil
		}
	}
	if p := w.staticArrowPress; p != nil && captured != nil {
		inside := nodeRef(hover) == captured.arrows[p.axis][p.end].node
		if p.hold.Advance(localMillis(now), inside, func() int64 { return localMillis(time.Now()) }) {
			if err := captured.arrowStep(p.axis, p.end); err != nil {
				return err
			}
		}
	}
	if p := w.staticArrowPress; p != nil && p.table != nil {
		b := p.table
		inside := nodeRef(hover) == b.arrows[p.end].node
		if b.enabled() && p.hold.Advance(localMillis(now), inside, func() int64 { return localMillis(time.Now()) }) {
			if err := b.command(uint32(1+p.end), 1); err != nil {
				return err
			}
		}
	}
	if p := w.staticArrowPress; p != nil && p.panel != nil {
		b := p.panel
		kind, _, err := b.hoverAt(nodeRef(hover))
		if err != nil {
			return err
		}
		if b.enabled() && p.hold.Advance(localMillis(now), kind == 1+p.end, func() int64 { return localMillis(time.Now()) }) {
			if err := b.command(uint32(1+p.end), 1); err != nil {
				return err
			}
		}
	}
	for _, c := range controls {
		if !c.current() {
			continue
		}
		s := c.liveScene()
		enabled := c.inputCurrent() && !c.state.Pending
		for axis := range 2 {
			if !c.barVisible(axis) {
				continue
			}
			for end, arrow := range c.arrows[axis] {
				if arrow == nil {
					continue
				}
				state := "Default"
				if active == 0 {
					state = "Winoff"
					if !enabled {
						state = "WinoffDisable"
					}
				} else if !enabled {
					state = "Disable"
				} else if nodeRef(hover) == arrow.node {
					state = "Rollover"
					if p := w.staticArrowPress; p != nil && p.key == c.target() && p.axis == axis && p.end == end {
						state = "Press"
					}
				}
				arrow.skin.show(&s, state)
			}
		}
		if err := c.inputResult(s.err); err != nil {
			return err
		}
	}
	if err := w.advanceStaticEditMiddle(now, active != 0, int(held), nodeRef(hover)); err != nil {
		return err
	}
	for _, d := range append([]*nativeTable(nil), w.nativeTables...) {
		if b := d.scrollPresentation; b != nil && b.live() && b.input {
			if err := b.paint(active != 0, nodeRef(hover)); err != nil {
				return err
			}
		}
	}
	for _, b := range w.currentTabScrollBars() {
		if err := b.paint(active != 0, nodeRef(hover)); err != nil {
			return err
		}
	}
	return nil
}

func (c *staticEdit) checkArrowBar(s *scene, axis int) error {
	if !s.checkNativeGuard() {
		return s.err
	}
	actual := s.observedRect(c.bar[axis])
	s.checkNativeGuard()
	if s.err != nil {
		return s.err
	}
	want := [2]int32{c.state.Client[0], c.metrics.Scroll[1]}
	if axis == 1 {
		want = [2]int32{c.metrics.Scroll[0], c.state.Client[1]}
	}
	if actual[2] != float32(want[0]) || actual[3] != float32(want[1]) {
		return fmt.Errorf("StaticEdit source/native bar extent differs: axis%d actual%v want%v", axis, actual[2:], want)
	}
	return nil
}
