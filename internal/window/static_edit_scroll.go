//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "pointer.h"
#include "texture.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"runtime/cgo"
	"time"
	"unsafe"

	"bonasusx5/internal/gfc"
)

type staticEditRangeState struct {
	Geometry   gfc.ScrollGeometry
	Range      gfc.ScrollRange
	Inside     bool
	HoverSide  int
	ShaftState [3]string
	GripState  string
	Ready      bool
}

type staticEditMiddle = scrollMiddleVisual

type staticEditScrollPress struct {
	panel               *tabScrollBar
	panelShape          tabScrollShape
	table               *nativeTableScroll
	tableShape          nativeTableScrollShape
	input               staticEditReceipt
	key                 staticEditTarget
	shape               staticEditShape
	validated           staticEditVersion
	axis                int
	drag                *gfc.ScrollDrag
	hold                gfc.ScrollPageHold
	forward, pageActive bool
	point, cross        int32
}

func (c *staticEdit) cancelScrollPress() {
	w := c.window
	if c.current() && w.staticScrollPress != nil && w.staticScrollPress.key == c.target() {
		w.staticScrollPress = nil
	}
}

func (c *staticEdit) pageHeightProfile(p *staticEditScrollPress) bool {
	if p == nil || p.drag != nil || p.axis != 1 || p.key != c.target() ||
		!c.accepts(p.input) || c.font != p.shape.font ||
		c.metrics != p.shape.metrics || c.textHeight != p.shape.height || c.widget.Justify != p.shape.justify ||
		!c.state.Bars.Vertical || c.state.Bars.Horizontal || c.state.Client[1] <= 0 ||
		c.state.Full[1] != c.state.Client[1] {
		return false
	}
	state := c.state
	state.Offset, state.Scroll = [2]int32{}, [2]staticEditRangeState{}
	state.Full[1], state.Client[1], state.Pending = p.shape.state.Full[1], p.shape.state.Client[1], p.shape.state.Pending
	if state != p.shape.state {
		return false
	}
	g, err := gfc.StaticEditScrollGeometry(c.state.Client[1], c.state.Content[1], c.state.Client[1],
		c.metrics.BarArrows[1][0].Preferred[1], c.metrics.BarArrows[1][1].Preferred[1], c.metrics.BarMiddle[1].Minimum)
	return err == nil && g.Maximum > 0 && g.Travel > 0 &&
		c.state.Offset[1] >= 0 && c.state.Offset[1] <= g.Maximum
}

func (c *staticEdit) pageHeightShape(p *staticEditScrollPress, shape staticEditShape) bool {
	if !c.pageHeightProfile(p) || shape.rect[2] != float32(c.state.Client[0]) ||
		shape.rect[3] != float32(c.state.Client[1]) {
		return false
	}
	shape.state.Full[1], shape.state.Client[1] = p.shape.state.Full[1], p.shape.state.Client[1]
	shape.state.Pending, shape.rect[3] = p.shape.state.Pending, p.shape.rect[3]
	return shape == p.shape
}

func (c *staticEdit) clearPagePresentation() error {
	state := &c.state.Scroll[1]
	name := "Default"
	if !c.inputCurrent() || state.Range.Maximum <= 0 {
		name = "Disable"
	}
	state.Inside, state.HoverSide = false, -1
	state.ShaftState, state.GripState = [3]string{name, name, name}, name
	s := c.liveScene()
	c.placeBarMiddle(&s, 1)
	return s.err
}

func (t *DialogTree) preflightStaticPage() error {
	p := t.window.staticScrollPress
	if p == nil || p.drag != nil {
		return nil
	}
	for _, tree := range []*DialogTree{t, t.popup} {
		if tree == nil {
			continue
		}
		for _, c := range tree.staticEdits {
			if c.current() || !c.pageHeightProfile(p) {
				continue
			}
			s := scene{w: tree.window, tree: tree}
			if err := c.checkArrowBar(&s, 1); err != nil {
				return err
			}
			shape, err := c.layoutShape()
			if err != nil {
				return err
			}
			if shape != p.shape && !c.pageHeightShape(p, shape) {
				return c.clearPagePresentation()
			}
		}
	}
	return nil
}

func scrollAxisRect(axis int, start, length, cross int32) gfc.Rect {
	if axis == 0 {
		return gfc.Rect{X: start, Width: length, Height: cross}
	}
	return gfc.Rect{Y: start, Width: cross, Height: length}
}

func (c *staticEdit) scrollCross(axis int) int32 { return c.metrics.Scroll[1-axis] }

func (c *staticEdit) syncBarMiddle(s *scene, axis int) {
	if s.err != nil {
		return
	}
	if !c.barVisible(axis) {
		c.state.Scroll[axis] = staticEditRangeState{}
		return
	}
	m := c.metrics.BarMiddle[axis]
	if m.Inset != [2]int32{} {
		s.err = fmt.Errorf("StaticEdit Scroll nonzero GripInset requires its source layout adapter")
		return
	}
	client, content := c.state.Client[axis], c.state.Content[axis]
	first, last := c.metrics.BarArrows[axis][0].Preferred[axis], c.metrics.BarArrows[axis][1].Preferred[axis]
	var g gfc.ScrollGeometry
	var err error
	if track := int64(client) - int64(first) - int64(last); track > 0 && track < int64(m.Minimum) && content > client {

		g, err = gfc.SourceScrollRangeGeometry(content-client, content-1, client, first, last, m.Minimum, m.Inset)
	} else {
		g, err = gfc.StaticEditScrollGeometry(client, content, client, first, last, m.Minimum)
	}
	if err != nil {
		s.err = fmt.Errorf("StaticEdit axis %d client %v content %v: %w", axis, c.state.Client, c.state.Content, err)
		return
	}
	state := &c.state.Scroll[axis]
	if !state.Ready || state.Geometry != g {
		r, err := gfc.NewScrollRange(g.Maximum, g.Travel, c.state.Offset[axis])
		if err != nil {
			s.err = err
			return
		}
		if axis == 1 && state.Ready && c.pageHeightProfile(s.w.staticScrollPress) {
			state.Geometry, state.Range = g, r
		} else {
			*state = staticEditRangeState{Geometry: g, Range: r, Ready: true, HoverSide: -1}
		}
	} else if p := s.w.staticScrollPress; p != nil && p.drag != nil && p.key == c.target() && p.axis == axis &&
		c.accepts(p.input) && p.drag.Range.Maximum == g.Maximum && p.drag.Range.Travel == g.Travel {

		state.Range = p.drag.Range
	} else if err := state.Range.SetValue(c.state.Offset[axis]); err != nil {
		s.err = err
		return
	}
	if state.GripState == "" || !c.inputCurrent() || state.Range.Maximum <= 0 {
		name := "Default"
		if !c.inputCurrent() || state.Range.Maximum <= 0 {
			name = "Disable"
		}
		state.GripState, state.ShaftState = name, [3]string{name, name, name}
	}
	if c.middle[axis] == nil {
		middle, err := c.newBarMiddle(s, axis)
		if err != nil {
			s.err = err
			return
		}
		c.middle[axis] = middle
	}
	c.placeBarMiddle(s, axis)
}

func (c *staticEdit) newBarMiddle(s *scene, axis int) (*staticEditMiddle, error) {
	m, err := s.newScrollMiddle(c.bar[axis], axis, c.scrollCross(axis),
		c.metrics.BarMiddle[axis], c.state.Scroll[axis].Geometry, 0)
	if err != nil {
		return nil, err
	}
	if err = c.installMiddleInput(s, axis, m.node, false); err != nil {
		return nil, err
	}

	m.keepGrip = true
	if m.grip == nil {
		if err = m.createGrip(s, axis, c.scrollCross(axis), c.metrics.BarMiddle[axis].Minimum, 0); err != nil {
			return nil, err
		}
	}
	if err = c.installMiddleInput(s, axis, m.grip, true); err != nil {
		return nil, err
	}
	return m, s.err
}

func (c *staticEdit) placeBarMiddle(s *scene, axis int) {
	state := c.state.Scroll[axis]
	if err := c.middle[axis].place(s, axis, c.scrollCross(axis), state.Geometry,
		state.Range, state.ShaftState, state.GripState); err != nil {
		s.err = err
	}
}

func scrollPoint(axis int, x, y float32) (point, cross int32, err error) {
	if math.IsNaN(float64(x)) || math.IsNaN(float64(y)) ||
		float64(x) < math.MinInt32 || float64(x) > math.MaxInt32 || float64(y) < math.MinInt32 || float64(y) > math.MaxInt32 {
		return 0, 0, fmt.Errorf("Scroll pointer outside source signed coordinates")
	}
	if axis == 0 {
		return int32(x), int32(y), nil
	}
	return int32(y), int32(x), nil
}

func (c *staticEdit) scrollSide(axis int, point int32) int {
	state := c.state.Scroll[axis]
	if point < state.Range.Pixel {
		return 0
	}
	if point >= state.Range.Pixel+state.Geometry.Grip {
		return 1
	}
	return -1
}

func (c *staticEdit) scrollHover(axis int, inside bool, point int32) {
	m := c.middle[axis]
	if m == nil {
		return
	}
	p := c.window.staticScrollPress
	page := p != nil && p.key == c.target() && p.axis == axis && p.drag == nil
	state := &c.state.Scroll[axis]
	if !inside {
		state.HoverSide = -1
	} else if !state.Inside || !page {
		state.HoverSide = c.scrollSide(axis, point)
	}
	state.Inside = inside
}

func (c *staticEdit) pageEligible(p *staticEditScrollPress) bool {
	state := c.state.Scroll[p.axis]
	if p.point < 0 || p.point > state.Geometry.Track || p.cross < 0 || p.cross >= c.scrollCross(p.axis) {
		return false
	}
	side := 0
	if p.forward {
		side = 1
	}
	return c.scrollSide(p.axis, p.point) == side
}

func (c *staticEdit) installMiddleInput(s *scene, axis int, node nodeRef, grip bool) error {
	h := cgo.NewHandle(func(event GroundEvent) {
		if !c.current() {
			return
		}
		view := c.liveScene()
		if c.barWheelEvent(&view, axis, node, event) {
			return
		}
		if event.Motion {
			point, _, err := scrollPoint(axis, event.X, event.Y)
			if err != nil {
				c.fail(err)
				return
			}
			if grip {
				point += c.state.Scroll[axis].Range.Pixel
			}
			c.scrollHover(axis, true, point)
			return
		}
		if event.Button != 1 {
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
		w := c.window
		w.staticArrowPress, w.staticScrollPress, w.staticLinkPress = nil, nil, nil
		if c.inputError() != nil || c.state.Pending || !c.inputCurrent() {
			return
		}
		state := c.state.Scroll[axis]
		if !state.Ready || state.Range.Maximum <= 0 || state.Range.Travel <= 0 {
			return
		}
		point, cross, err := scrollPoint(axis, event.X, event.Y)
		if err != nil {
			c.fail(err)
			return
		}
		extent := state.Geometry.Track
		if grip {
			extent = state.Geometry.Grip
		}
		if point < 0 || point >= extent || cross < 0 || cross >= c.scrollCross(axis) {
			return
		}
		if grip {
			point += state.Range.Pixel
		}
		var active C.int
		var failure C.x5_win_error
		if C.x5_button_window_focus(w.native, unsafe.Pointer(c.hostRoot()), &active, &failure) == 0 {
			c.fail(errors.New(C.GoString(&failure.text[0])))
			return
		}
		if active == 0 {
			return
		}
		if err = c.checkArrowBar(&view, axis); err != nil {
			c.fail(err)
			return
		}
		shape, err := c.layoutShape()
		if err != nil {
			c.fail(err)
			return
		}
		p := &staticEditScrollPress{input: c.receipt(), key: c.target(), shape: shape, validated: c.version(), axis: axis, point: point, cross: cross}
		if grip {
			drag, err := gfc.BeginScrollDrag(state.Range, point)
			if err != nil {
				c.fail(err)
				return
			}
			p.drag = &drag
			w.staticScrollPress = p

			c.applyScrollTracking(&view, p)
		} else {
			side := c.scrollSide(axis, point)
			if side < 0 {
				return
			}
			p.forward, p.pageActive = side == 1, true
			delays := c.metrics.BarMiddle[axis]

			if err = p.hold.Begin(localMillis(time.Now()), delays.First, delays.Repeat, delays.RepeatAfterFirst); err != nil {
				c.fail(err)
				return
			}
			w.staticScrollPress = p
			c.scrollHover(axis, true, point)
			if err = c.pageStep(p); err == nil && w.staticScrollPress == p {
				err = p.hold.Begin(localMillis(time.Now()), delays.First, delays.Repeat, delays.RepeatAfterFirst)
			}
			if err != nil {
				w.staticScrollPress = nil
				c.fail(err)
				return
			}
		}
		if view.err != nil {
			w.staticScrollPress = nil
			c.fail(view.err)
		}
	})
	c.keepSignal(h)
	var failure C.x5_win_error
	if C.x5_control_local_pointer(s.w.native, unsafe.Pointer(node), C.uintptr_t(h), &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	return nil
}

func (c *staticEdit) applyScrollTracking(s *scene, p *staticEditScrollPress) {
	c.state.Scroll[p.axis].Range = p.drag.Range
	c.state.Offset[p.axis] = p.drag.TrackingValue
	c.placeText(s)
	c.placeBarMiddle(s, p.axis)
}

func (c *staticEdit) pageStep(p *staticEditScrollPress) error {
	offset, err := gfc.StaticEditPageStep(c.state.Offset, c.state.Client, c.state.Content, p.axis, p.forward)
	if err != nil {
		return err
	}
	c.state.Offset = offset
	s := c.liveScene()
	c.placeText(&s)
	c.syncBars(&s)
	return c.inputResult(s.err)
}

func (w *Window) staticScrollControl() (*staticEdit, error) {
	p := w.staticScrollPress
	if p == nil {
		return nil, nil
	}
	if p.panel != nil {
		live, err := p.panel.capture(p.panelShape, p.drag == nil)
		if !live && w.staticScrollPress == p {
			if controlInputTraceEnabled {
				c := p.panel.client
				observeControlInput("scroll-capture-lost", map[string]any{"Axis": p.axis, "Ready": p.panel.ready, "Current": c.current() != nil, "Dirty": c.dirty, "Validated": c.validated})
			}
			w.staticScrollPress = nil
		}
		return nil, err
	}
	if p.table != nil {
		live, err := p.table.capture(p.tableShape, p.drag == nil)
		if !live && w.staticScrollPress == p {
			w.staticScrollPress = nil
		}
		return nil, err
	}
	c := w.staticEditReceiver(p.key)
	if c == nil || !c.current() || c.inputError() != nil || (c.state.Pending && !c.pageHeightProfile(p)) || !c.barVisible(p.axis) || c.middle[p.axis] == nil {
		w.staticScrollPress = nil
		return nil, nil
	}
	if p.validated != c.version() {
		if !c.accepts(p.input) {
			w.staticScrollPress = nil
			return nil, nil
		}
		p.validated = c.version()
	}
	view := c.liveScene()
	if err := c.checkArrowBar(&view, p.axis); err != nil {
		w.staticScrollPress = nil
		return nil, err
	}
	shape, err := c.layoutShape()
	if err != nil {
		w.staticScrollPress = nil
		return nil, err
	}
	if shape != p.shape && !c.pageHeightShape(p, shape) {
		w.staticScrollPress = nil
		if c.pageHeightProfile(p) {
			return nil, c.inputResult(c.clearPagePresentation())
		}
		return nil, nil
	}
	return c, nil
}

func (w *Window) finishStaticScroll(cancel bool) (bool, error) {
	if w.staticScrollPress == nil {
		return false, nil
	}
	c, err := w.staticScrollControl()
	if err != nil {
		return true, err
	}
	if p := w.staticScrollPress; p != nil && p.panel != nil {
		return p.panel.finish(p, cancel)
	}
	if p := w.staticScrollPress; p != nil && p.table != nil {
		return p.table.finish(p, cancel)
	}
	if c == nil {
		return false, nil
	}
	p := w.staticScrollPress
	if p.drag == nil {
		w.staticScrollPress = nil
		return true, nil
	}

	if cancel {
		w.staticScrollPress = nil
	}
	var r gfc.ScrollRange
	if cancel {
		r, err = p.drag.Cancel()
	} else {
		r, err = p.drag.Release()
	}
	w.staticScrollPress = nil
	if err != nil {
		return true, err
	}
	c.state.Scroll[p.axis].Range, c.state.Offset[p.axis] = r, r.Value
	s := c.liveScene()
	c.placeText(&s)
	c.placeBarMiddle(&s, p.axis)
	return true, c.inputResult(s.err)
}

func (w *Window) staticScrollPointer(op int, x, y float32) (bool, error) {
	if w.staticScrollPress == nil {
		return false, nil
	}
	if op == 3 {

		_, err := w.finishStaticScroll(false)
		return false, err
	}
	if op == 9 {
		if w.staticScrollPress.drag != nil {
			return w.finishStaticScroll(true)
		}
		return false, nil
	}
	if op != 2 {
		return false, nil
	}
	c, err := w.staticScrollControl()
	if err != nil {
		return true, err
	}
	if p := w.staticScrollPress; p != nil && p.panel != nil {
		return p.panel.motion(p, x, y)
	}
	if p := w.staticScrollPress; p != nil && p.table != nil {
		return p.table.motion(p, x, y)
	}
	if c == nil {
		return false, nil
	}
	p := w.staticScrollPress
	s := c.liveScene()
	rect := s.observedRect(c.middle[p.axis].node)
	if s.err != nil {
		return true, c.inputResult(s.err)
	}
	point, cross, err := scrollPoint(p.axis, x-rect[0], y-rect[1])
	if err != nil {
		return true, err
	}
	if p.drag != nil {
		changed, err := p.drag.Move(point)
		if err != nil {
			return true, err
		}
		if changed {
			c.applyScrollTracking(&s, p)
		}
	} else {
		p.point, p.cross = point, cross
		p.pageActive = c.pageEligible(p)

		var hover unsafe.Pointer
		var failure C.x5_win_error
		if C.x5_hover_control(w.native, unsafe.Pointer(c.hostRoot()), &hover, &failure) == 0 {
			return true, errors.New(C.GoString(&failure.text[0]))
		}
		m := c.middle[p.axis]
		c.scrollHover(p.axis, m.ownsHover(nodeRef(hover)), point)
	}
	return true, c.inputResult(s.err)
}

func (w *Window) advanceStaticEditMiddle(now time.Time, active bool, held int, hover nodeRef) error {
	captured, err := w.staticScrollControl()
	if err != nil {
		return err
	}
	if captured != nil && (!active || held&1 == 0) {

		w.staticScrollPress = nil
		s := captured.liveScene()
		captured.syncBars(&s)
		if err := captured.inputResult(s.err); err != nil {
			return err
		}
		captured = nil
	}
	if p := w.staticScrollPress; p != nil && p.drag == nil && captured != nil && p.hold.Advance(localMillis(now), func() int64 { return localMillis(time.Now()) }) {
		if p.pageActive {
			if captured.pageEligible(p) {
				if err := captured.pageStep(p); err != nil {
					return err
				}
			} else {
				p.pageActive = false
			}
		}
	}
	if p := w.staticScrollPress; p != nil && p.table != nil {
		b := p.table
		if !active || held&1 == 0 {
			w.staticScrollPress = nil
		} else if b.enabled() && p.drag == nil && p.hold.Advance(localMillis(now), func() int64 { return localMillis(time.Now()) }) {
			if err := b.heldPage(p); err != nil {
				return err
			}
		}
	}
	if p := w.staticScrollPress; p != nil && p.panel != nil {
		b := p.panel
		if !active || held&1 == 0 {
			w.staticScrollPress = nil
		} else if b.enabled() && p.drag == nil && p.hold.Advance(localMillis(now), func() int64 { return localMillis(time.Now()) }) {
			if err := b.heldPage(p); err != nil {
				return err
			}
		}
	}
controls:
	for _, c := range w.currentStaticEdits() {
		if !c.current() {
			continue
		}
		s := c.liveScene()
		enabled := c.inputCurrent() && (!c.state.Pending ||
			captured == c && w.staticScrollPress != nil && w.staticScrollPress.drag == nil)
		for axis, m := range c.middle {
			if !s.checkNativeGuard() {
				break
			}
			if m == nil || !c.barVisible(axis) {
				continue
			}
			hoverGrip := m.grip != nil && hover == m.grip
			over := m.ownsHover(hover)
			point := int32(0)
			if over {
				var xy [2]C.float
				var hit C.int
				var failure C.x5_win_error
				if C.x5_ground_hover(w.native, unsafe.Pointer(hover), &hit, &xy[0], &failure) == 0 {
					return errors.New(C.GoString(&failure.text[0]))
				}
				if hit != 0 {
					point, _, err = scrollPoint(axis, float32(xy[0]), float32(xy[1]))
					if err != nil {
						return err
					}
					if hoverGrip {
						point += c.state.Scroll[axis].Range.Pixel
					}
				} else {
					over = false
				}
			}
			p := w.staticScrollPress
			ours := p != nil && p.key == c.target() && p.axis == axis

			if !ours || p.drag != nil {
				c.scrollHover(axis, over, point)
			}
			allowed := enabled && c.state.Scroll[axis].Range.Maximum > 0
			names := [3]string{"Default", "Default", "Default"}
			grip := "Default"
			if !allowed {
				names = [3]string{"Disable", "Disable", "Disable"}
				grip = "Disable"
			} else {
				if ours && p.drag == nil && p.pageActive {
					i := 0
					if p.forward {
						i = 2
					}
					names[i] = "Press"
				} else if c.state.Scroll[axis].HoverSide >= 0 {
					i := 0
					if c.state.Scroll[axis].HoverSide == 1 {
						i = 2
					}
					names[i] = "Rollover"
				}
				if ours && p.drag != nil && (c.metrics.BarMiddle[axis].GripTrackedPress || hoverGrip) {
					grip = "Press"
				} else if hoverGrip {
					grip = "Rollover"
				}
			}
			if !active {
				off := func(state string) string {
					if state == "Default" {
						return "Winoff"
					}
					return "Winoff" + state
				}
				for i := range names {
					names[i] = off(names[i])
				}
				grip = off(grip)
			}
			c.state.Scroll[axis].ShaftState, c.state.Scroll[axis].GripState = names, grip
			for i := range m.shaft {
				paint := m.shaft[i].active
				if paint != nil {
					if err := m.shaft[i].show(&s, names[i], paint.rect); err != nil {
						if err = c.inputResult(err); err != nil {
							return err
						}
						continue controls
					}
				}
			}
			if !c.state.Scroll[axis].Geometry.GripPresent {
				continue
			}
			if err := m.gripSkin.show(&s, grip, scrollAxisRect(axis, 0, c.state.Scroll[axis].Geometry.Grip, c.scrollCross(axis))); err != nil {
				if err = c.inputResult(err); err != nil {
					return err
				}
				continue controls
			}
		}
		if err := c.inputResult(s.err); err != nil {
			return err
		}
	}
	return nil
}
