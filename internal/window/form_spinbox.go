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
	"math"
	"runtime/cgo"
	"time"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type formSpinState struct {
	source, value gfc.SpinBox
	draft         string
}

func cloneFormSpins(old map[int32]*formSpinState, content []gfc.PopupElement) map[int32]*formSpinState {
	out := make(map[int32]*formSpinState)
	for _, part := range content {
		if part.Kind == "SpinBox" && part.Spin != nil {
			if prior := old[part.Group]; prior != nil && prior.source == *part.Spin {
				v := *prior
				out[part.Group] = &v
			}
		}
	}
	return out
}

func formSpinValues(states map[int32]*formSpinState) map[int32]int32 {
	if len(states) == 0 {
		return nil
	}
	out := make(map[int32]int32, len(states))
	for id, state := range states {
		out[id] = state.value.ReturnValue()
	}
	return out
}

type spinFormat struct{ width, precision int32 }

func (f spinFormat) text(value float32) string {
	return fmt.Sprintf("%*.*f", int(f.width), int(f.precision), value)
}

func parseSpinText(text string) float32 {
	p := C.CString(text)
	defer C.free(unsafe.Pointer(p))
	return float32(C.strtod(p, nil))
}

type formSpinMeasure struct {
	styles            theme.SpinBoxStyles
	editWidth, height int32
}

func (s *scene) measureSpinBox(style theme.Style, spin *gfc.SpinBox, format spinFormat) (out formSpinMeasure, err error) {
	if spin == nil {
		return out, fmt.Errorf("SpinBox has no typed value")
	}

	if format.width < -1e6 || format.width > 1e6 || format.precision < 0 || format.precision > 1e6 {
		return out, fmt.Errorf("unrepresentable spinner format width=%d precision=%d", format.width, format.precision)
	}
	out.styles, err = style.StandardSpinBox()
	if err != nil {
		return out, err
	}
	font, err := s.w.titleFont(out.styles.Face)
	if err != nil {
		return out, err
	}
	ink, err := s.w.staticEditInkX(font)
	if err != nil {
		return out, err
	}
	count := max(len(format.text(spin.Minimum)), len(format.text(spin.Maximum)))
	g := out.styles.Geometry
	if count > 0 {
		g.Default[0] = 0
	}
	width, height := g.Preferred(int64(count)*int64(ink), int64(font.metrics.Height()))
	height = max(height, int64(out.styles.Arrows[0].Preferred[1])+int64(out.styles.Arrows[1].Preferred[1]))
	if width <= 0 || width > math.MaxInt32 || height <= 0 || height > math.MaxInt32 {
		return out, fmt.Errorf("invalid SpinBox preferred size %d,%d", width, height)
	}
	out.editWidth, out.height = int32(width), int32(height)
	return out, nil
}

type formSpinBox struct {
	key                gfc.PaintTarget
	target             *signalTarget
	source             gfc.ControlSource
	sent               float32
	format             spinFormat
	disabled           bool
	tree               *DialogTree
	handle             uint64
	group              int32
	root, edit, column nodeRef
	editWidth          int32
	arrows             [2]nodeRef
	styles             theme.SpinBoxStyles
	state              *formSpinState
	hold               gfc.ScrollArrowHold
	held               int
}

func (c *formSpinBox) current() bool {
	if !c.tree.current() {
		return false
	}
	w := c.tree.window
	if c.key.Owner != 0 {
		return w.gui == c.tree && c.tree.inputError == nil && !c.disabled
	}
	return w.gui != nil && w.gui.popup == c.tree && c.tree.frontForm() == c.handle && c.tree.inputError == nil
}

func (c *formSpinBox) restore(s *scene) {
	if !c.tree.alive() {
		s.err = errors.Join(s.err, errDialogTreeRetired)
		return
	}
	if !s.checkNativeGuard() {
		return
	}
	c.state.draft = c.format.text(c.state.value.Value)
	s.set(c.edit, "set_text", c.state.draft)
}

func (c *formSpinBox) commit(s *scene) {
	changed := c.state.value.Set(parseSpinText(c.state.draft))
	if changed {
		c.post()
	}
	c.restore(s)
}

func (c *formSpinBox) step(s *scene, up bool) {
	if c.state.value.Step(up) {
		c.post()
	}
	c.restore(s)
}

func (c *formSpinBox) post() {
	if c.target == nil {
		return
	}
	c.sent = c.state.value.Value
	c.target.inbox.Post(gfc.Input{Frame: c.target.frame, Dialog: c.key.Owner, Control: c.key.Index, SpinValue: c.sent, ControlSource: &c.source})
}
func (c *formSpinBox) listen(s *scene, node nodeRef, signal string, fn func(string)) {
	h := cgo.NewHandle(fn)
	c.tree.textSignals = append(c.tree.textSignals, h)
	s.listenText(node, signal, signal == "text_changed", h)
}

func (s *scene) drawSpinBox(parent nodeRef, t *DialogTree, q gfc.PopupForm, part gfc.PopupElement) {
	if s.err != nil {
		return
	}
	m, err := s.measureSpinBox(q.NamedStyle, part.Spin, spinFormat{})
	if err != nil {
		s.err = err
		return
	}
	id := q.Handle()
	states := t.spins[id]
	if states == nil {
		states = make(map[int32]*formSpinState)
		t.spins[id] = states
	}
	state := states[part.Group]
	if state == nil || state.source != *part.Spin {
		state = &formSpinState{source: *part.Spin, value: *part.Spin, draft: (spinFormat{}).text(part.Spin.Value)}
		states[part.Group] = state
	}
	c := &formSpinBox{tree: t, handle: id, group: part.Group, state: state, styles: m.styles, editWidth: m.editWidth, held: -1}
	c.root = s.add(parent, "Control")
	if part.Help != "" {
		s.tree.staticTips.bindControlHelp(s, c.root, q.NamedStyle, part.Help)
	}
	s.mountSpinBox(c, m, func(node nodeRef, role string) {
		t.trackForm(node, q, role, "", part.Group)
		if role == "SpinBox" {
			s.listenFormFocus(t, q, node, role)
		}
	})
}

func (s *scene) mountSpinBox(c *formSpinBox, m formSpinMeasure, track func(nodeRef, string)) {
	t := c.tree
	var err error
	s.set(c.root, "set_focus_mode", 2)
	s.set(c.root, "set_mouse_filter", 0)
	if track != nil {
		track(c.root, "SpinBox")
	}
	s.set(c.root, "set_h_size_flags", 3)
	s.set(c.root, "set_custom_minimum_size", vec2{float32(m.editWidth + max(m.styles.Arrows[0].Preferred[0], m.styles.Arrows[1].Preferred[0])), float32(m.height)})
	c.edit = s.add(c.root, "LineEdit")
	if s.err != nil {
		return
	}
	if err = s.standardEdit(c.edit, m.styles.Edit, m.styles.Face); err != nil {
		s.err = fmt.Errorf("SpinBox Edit: %w", err)
		return
	}
	s.set(c.edit, "set_h_size_flags", 0)
	s.set(c.edit, "set_v_size_flags", 1)
	s.set(c.edit, "set_custom_minimum_size", vec2{float32(m.editWidth), float32(m.height)})
	s.set(c.edit, "set_text", c.state.draft)
	if track != nil {
		track(c.edit, "SpinEdit")
	}
	column := s.add(c.root, "Control")
	c.column = column
	s.set(column, "set_mouse_filter", 1)
	for end, role := range []string{"SpinUp", "SpinDown"} {
		node := s.add(column, "Button")
		c.arrows[end] = node
		arrow := m.styles.Arrows[end]
		s.set(node, "set_h_size_flags", 1)
		s.set(node, "set_v_size_flags", 0)
		s.set(node, "set_custom_minimum_size", vec2{float32(arrow.Preferred[0]), float32(arrow.Preferred[1])})
		if s.err != nil {
			return
		}
		if err = s.flowButton(node, node, arrow.Style, role, nil); err != nil {
			s.err = fmt.Errorf("SpinBox %s: %w", role, err)
			return
		}
		if track != nil {
			track(node, role)
		}
		c.listen(s, node, "button_down", func(string) {
			if !c.current() {
				return
			}
			c.held = end
			c.tree.inputError = c.hold.Begin(localMillis(time.Now()), arrow.First, arrow.Repeat)
		})
		c.listen(s, node, "button_up", func(string) { c.hold.Cancel(); c.held = -1 })
		c.listen(s, node, "pressed", func(string) {
			if !c.current() {
				return
			}
			live := scene{w: c.tree.window, tree: c.tree}
			c.step(&live, end == 0)
			c.tree.inputError = errors.Join(c.tree.inputError, live.err)
		})
	}
	c.listen(s, c.edit, "text_changed", func(text string) {
		if c.current() {
			c.state.draft = text
		}
	})
	c.listen(s, c.edit, "focus_exited", func(string) {
		if c.tree.suppressSpinBlur || !c.current() {
			return
		}
		live := scene{w: c.tree.window, tree: c.tree}
		c.commit(&live)
		c.tree.inputError = errors.Join(c.tree.inputError, live.err)
	})
	h := cgo.NewHandle(func(key int) bool {
		if !c.current() {
			return false
		}
		live := scene{w: c.tree.window, tree: c.tree}
		if live.integer(c.edit, "has_focus") == 0 || live.integer(c.edit, "is_visible_in_tree") == 0 || live.integer(c.edit, "is_editable") == 0 || live.integer(c.edit, "has_ime_text") != 0 {
			c.tree.inputError = errors.Join(c.tree.inputError, live.err)
			return false
		}
		if key == 13 {
			c.commit(&live)
		} else if key == 27 {
			c.restore(&live)
		} else {
			return false
		}
		c.tree.inputError = errors.Join(c.tree.inputError, live.err)
		return true
	})
	t.textSignals = append(t.textSignals, h)
	var failure C.x5_win_error
	if C.x5_edit_keys_listen(s.w.native, unsafe.Pointer(c.edit), C.uintptr_t(h), 3, &failure) == 0 {
		s.err = errors.New(C.GoString(&failure.text[0]))
		return
	}

	wheel := cgo.NewHandle(func(event GroundEvent) {
		if !c.current() || event.Motion || !event.Pressed || event.Button < 4 || event.Button > 5 {
			return
		}
		live := scene{w: c.tree.window, tree: c.tree}
		live.set(c.root, "accept_event")
		c.step(&live, event.Button == 4)
		c.tree.inputError = errors.Join(c.tree.inputError, live.err)
	})
	t.textSignals = append(t.textSignals, wheel)
	if C.x5_control_pointer(s.w.native, unsafe.Pointer(c.root), C.uintptr_t(wheel), nil, 0, &failure) == 0 {
		s.err = errors.New(C.GoString(&failure.text[0]))
		return
	}
	c.listen(s, c.root, "resized", func(string) {
		if !c.tree.alive() {
			return
		}
		live := scene{w: c.tree.window, tree: c.tree}
		c.layout(&live)
		if live.err != nil {
			c.tree.inputError = errors.Join(c.tree.inputError, live.err)
		}
	})
	t.spinControls = append(t.spinControls, c)
}

func (c *formSpinBox) layout(s *scene) {
	rect := s.observedRect(c.root)
	if s.err != nil || rect[2] <= 0 || rect[3] <= 0 {
		return
	}
	a := c.styles.Arrows
	width := max(a[0].Preferred[0], a[1].Preferred[0])
	sizes, err := gfc.AllocateBoxAxis([]gfc.BoxMeasure{
		{Minimum: c.editWidth, Preferred: c.editWidth, Maximum: math.MaxInt32},
		{Minimum: width, Preferred: width, Maximum: math.MaxInt32},
	}, int32(rect[2]))
	if err != nil {
		s.err = err
		return
	}
	height := a[0].Preferred[1] + a[1].Preferred[1]
	s.place(c.edit, gfc.Rect{Width: sizes[0], Height: int32(rect[3])})
	s.place(c.column, gfc.Rect{X: sizes[0], Y: int32(rect[3])/2 - height/2, Width: sizes[1], Height: height})
	heights, err := gfc.AllocateBoxAxis([]gfc.BoxMeasure{
		{Minimum: a[0].Preferred[1], Preferred: a[0].Preferred[1], Maximum: math.MaxInt32},
		{Minimum: a[1].Preferred[1], Preferred: a[1].Preferred[1], Maximum: math.MaxInt32},
	}, height)
	if err != nil {
		s.err = err
		return
	}
	s.place(c.arrows[0], gfc.Rect{Width: sizes[1], Height: heights[0]})
	s.place(c.arrows[1], gfc.Rect{Y: heights[0], Width: sizes[1], Height: heights[1]})
}

func (t *DialogTree) advanceSpinBoxes(active bool) error {
	if !t.alive() || len(t.spinControls) == 0 {
		return nil
	}
	var hover unsafe.Pointer
	var held C.int
	var failure C.x5_win_error
	if C.x5_hover_control(t.window.native, unsafe.Pointer(t.root), &hover, &failure) == 0 || C.x5_held_buttons(t.window.native, &held, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	now := localMillis(time.Now())
	for _, c := range t.spinControls {
		if !active || !c.current() || held&1 == 0 {
			c.hold.Cancel()
			c.held = -1
			continue
		}
		if c.held < 0 {
			continue
		}
		if c.hold.Advance(now, nodeRef(hover) == c.arrows[c.held], func() int64 { return localMillis(time.Now()) }) {
			s := scene{w: t.window, tree: t}
			c.step(&s, c.held == 0)
			if s.err != nil {
				return s.err
			}
		}
	}
	return t.inputError
}
