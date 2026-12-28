//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "scene.h"
#include "texture.h"
*/
import "C"
import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"errors"
	"fmt"
	"runtime/cgo"
	"time"
	"unsafe"
)

type flyoutGroup struct {
	anchor              int
	rows                []int
	panel, scroll       nodeRef
	x, y, width, height int
}
type flyoutButton struct {
	node, label, highlight nodeRef
	group, height          int
}
type menuArrow struct {
	button nodeRef
	height int
}
type FlyoutBounds struct {
	Ordinal             int
	X, Y, Width, Height int
	Submenu             bool
	Text                string
}
type FlyoutView struct {
	window        *Window
	menu          *gfc.Flyout
	root, parent  nodeRef
	groups        []flyoutGroup
	buttons       map[int]flyoutButton
	signals       []cgo.Handle
	active, hover int
	deadline      time.Time
	sent          bool
	metrics       theme.MenuMetrics
	normal        *titleFont
	selectedFace  *titleFont
	style         theme.Style
	sub           map[int]int
	reply         func(gfc.FlyoutReply)
	selected      int
	keyError      error
	width, height int
}

func (f *FlyoutView) Close() error {
	if f.window != nil && f.root != nil {
		if e := f.window.check(); e != nil {
			return e
		}
		C.x5_scene_destroy(f.window.native, unsafe.Pointer(f.root))
	}
	for _, sig := range f.signals {
		sig.Delete()
	}
	*f = FlyoutView{}
	return nil
}
func (f *FlyoutView) Bounds() ([]FlyoutBounds, error) {
	if f.root == nil || f.sent {
		return nil, nil
	}
	var out []FlyoutBounds
	for i := range f.menu.Rows {
		b, ok := f.buttons[i]
		if !ok || b.group != 0 && b.group != f.active {
			continue
		}
		var r [4]C.float
		var failure C.x5_win_error
		if C.x5_control_rect(f.window.native, unsafe.Pointer(b.node), &r[0], &failure) == 0 {
			return nil, errors.New(C.GoString(&failure.text[0]))
		}
		out = append(out, FlyoutBounds{i, int(r[0]), int(r[1]), int(r[2]), int(r[3]), f.menu.Rows[i].Kind == gfc.FlyoutBegin, f.menu.Rows[i].Text})
	}
	return out, nil
}
func (f *FlyoutView) listen(s *scene, node nodeRef, name string, call func()) {
	h := cgo.NewHandle(func(string) {
		if !f.sent {
			call()
		}
	})
	f.signals = append(f.signals, h)
	s.listenText(node, name, false, h)
}
func (f *FlyoutView) show(s *scene, group int) {
	if f.active == group {
		return
	}
	if f.active > 0 {
		s.set(f.groups[f.active].panel, "hide")
	}
	f.active = group
	if group <= 0 {
		return
	}
	g := &f.groups[group]
	if g.panel == nil {
		if e := f.drawGroup(s, group, f.sub, f.style, f.reply); e != nil {
			s.err = e
			return
		}
	}
	host := f.buttons[g.anchor]
	var r [4]C.float
	var fail C.x5_win_error
	if C.x5_control_rect(f.window.native, unsafe.Pointer(host.node), &r[0], &fail) == 0 {
		s.err = errors.New(C.GoString(&fail.text[0]))
		return
	}
	x := int(r[0] + r[2])
	if x+g.width > f.width {
		x = int(r[0]) - g.width
	}
	y := min(int(r[1]), f.height-g.height)
	g.x, g.y = max(0, x), max(0, y)
	s.set(g.panel, "set_position", vec2{float32(g.x), float32(g.y)})
	s.set(g.panel, "show")
}
func (f *FlyoutView) Sync(w *Window, m *gfc.Flyout, st *theme.Style, width, height int, reply func(gfc.FlyoutReply)) error {
	if f.keyError != nil {
		return f.keyError
	}
	if m == nil {
		return f.Close()
	}
	if f.menu != m {
		if e := f.Close(); e != nil {
			return e
		}
		if st == nil {
			return errors.New("active flyout lacks a standard menu theme")
		}
		if e := f.open(w, m, *st, width, height, reply); e != nil {
			f.Close()
			return e
		}
	}
	s := scene{w: w}
	if !f.sent {
		if s.integer(f.root, "get_index")+1 != s.integer(f.parent, "get_child_count") {
			s.set(f.parent, "move_child", f.root, -1)
		}
		if !f.deadline.IsZero() && !time.Now().Before(f.deadline) {
			f.deadline = time.Time{}
			f.show(&s, f.hover)
		}
	}
	return s.err
}
func (f *FlyoutView) open(w *Window, m *gfc.Flyout, st theme.Style, width, height int, reply func(gfc.FlyoutReply)) error {
	metrics, e := st.MenuMetrics()
	if e != nil {
		return e
	}
	*f = FlyoutView{window: w, menu: m, buttons: make(map[int]flyoutButton), metrics: metrics, style: st, reply: reply, selected: -1, width: width, height: height}
	f.normal, e = w.titleFont(metrics.Font)
	if e != nil {
		return e
	}
	f.selectedFace, e = w.titleFont(metrics.SelectedFont)
	if e != nil {
		return e
	}
	var parent unsafe.Pointer
	var fail C.x5_win_error
	if C.x5_scene_parent(w.native, &parent, &fail) == 0 {
		return errors.New(C.GoString(&fail.text[0]))
	}
	s := scene{w: w}
	f.parent = nodeRef(parent)
	f.root = s.add(f.parent, "Control")
	s.set(f.root, "set_mouse_filter", 2)
	s.set(f.root, "set_z_index", 4095)
	s.set(f.root, "set_size", vec2{float32(width), float32(height)})
	f.groups = []flyoutGroup{{anchor: -1}}
	pending := flyoutGroup{anchor: -1}
	finish := func() {
		if pending.anchor >= 0 {
			f.groups[0].rows = append(f.groups[0].rows, pending.anchor)
			f.groups = append(f.groups, pending)
			pending = flyoutGroup{anchor: -1}
		}
	}
	for i, row := range m.Rows {
		switch row.Kind {
		case gfc.FlyoutBegin:
			pending = flyoutGroup{anchor: i}
		case gfc.FlyoutEnd:
			finish()
		case gfc.FlyoutAction:
			if pending.anchor >= 0 {
				pending.rows = append(pending.rows, i)
			} else {
				f.groups[0].rows = append(f.groups[0].rows, i)
			}
		}
	}
	finish()
	subs := map[int]int{}
	for j := 1; j < len(f.groups); j++ {
		subs[f.groups[j].anchor] = j
	}
	f.sub = subs
	if e = f.drawGroup(&s, 0, subs, st, reply); e != nil {
		return e
	}
	g := &f.groups[0]
	g.x = max(0, min(m.X, width-g.width))
	g.y = max(0, min(m.Y, height-g.height))
	s.set(g.panel, "set_position", vec2{float32(g.x), float32(g.y)})
	return s.err
}
func (f *FlyoutView) drawGroup(s *scene, i int, subs map[int]int, st theme.Style, reply func(gfc.FlyoutReply)) error {
	g := &f.groups[i]
	m := f.metrics
	g.panel = s.add(f.root, "Control")
	s.set(g.panel, "set_mouse_filter", 0)
	s.set(g.panel, "set_clip_contents", true)

	convert := func(a [4]uint8) rgba {
		return rgba{float32(a[0]) / 255, float32(a[1]) / 255, float32(a[2]) / 255, float32(a[3]) / 255}
	}

	sc := s.add(g.panel, "ScrollContainer")
	g.scroll = sc
	s.set(sc, "set_horizontal_scroll_mode", 0)
	s.set(sc, "set_force_pass_scroll_events", false)
	stack := s.add(sc, "VBoxContainer")
	s.set(stack, "add_theme_constant_override", "separation", 0)
	s.set(stack, "set_h_size_flags", 3)
	left := m.Border[0] + m.Margin[0]
	top := m.Border[1] + m.Margin[1]
	right := m.Border[2] + m.Margin[2]
	bottom := m.Border[3] + m.Margin[3]
	inset := m.ImageColumn + m.ImageSpace + m.TextMargin[0]
	minw := m.Minimum[0]
	total := top + bottom
	var arrows []menuArrow
	for _, id := range g.rows {
		button := s.add(stack, "Button")
		s.set(button, "set_flat", true)
		s.set(button, "set_focus_mode", 0)
		s.set(button, "set_toggle_mode", true)
		var fail C.x5_win_error
		if s.err != nil {
			return s.err
		}
		if C.x5_blank_button(s.w.native, unsafe.Pointer(button), &fail) == 0 {
			return errors.New(C.GoString(&fail.text[0]))
		}
		label, plain, tw, th := s.flyoutCaption(button, f.menu.Rows[id].Text, st, f.normal, f.selectedFace)
		if s.err != nil {
			return s.err
		}
		s.set(label, "add_theme_color_override", "default_color", convert(m.Text))
		s.set(button, "set_accessibility_name", plain)
		h := max(m.Minimum[1], th+m.TextMargin[1]+m.TextMargin[3])
		f.buttons[id] = flyoutButton{node: button, label: label, group: i, height: h}
		wd := max(m.TextMinimum, tw)
		roww := inset + wd + m.TextMargin[2] + m.TextSpace + m.ArrowSpace + m.ArrowColumn
		minw = max(minw, roww+left+right)
		total += h
		s.set(label, "set_position", vec2{float32(inset), float32(m.TextMargin[1])})
		s.set(label, "set_size", vec2{float32(wd), float32(h - m.TextMargin[1] - m.TextMargin[3])})
		s.set(button, "set_custom_minimum_size", vec2{0, float32(h)})
		if sub := subs[id]; sub > 0 {
			arrows = append(arrows, menuArrow{button, h})
			f.listen(s, button, "pressed", func() { f.hover = sub; f.deadline = time.Now() })
			f.listen(s, button, "mouse_entered", func() { f.hover = sub; f.deadline = time.Now().Add(time.Duration(m.DropDownDelay) * time.Millisecond) })
		} else {
			f.listen(s, button, "pressed", func() { f.sent = true; reply(gfc.FlyoutReply{Serial: f.menu.Serial, Ordinal: id}) })
			if i == 0 {
				f.listen(s, button, "mouse_entered", func() { f.hover = 0; f.deadline = time.Now().Add(time.Duration(m.HideDelay) * time.Millisecond) })
			} else {
				f.listen(s, button, "mouse_entered", func() { f.deadline = time.Time{} })
			}
		}
	}
	if s.err != nil {
		return s.err
	}
	g.width = min(f.width, minw)
	g.height = min(f.height, max(total, m.Minimum[1]+top+bottom))
	if g.width <= left+right || g.height <= top+bottom {
		return fmt.Errorf("flyout cannot fit in client %dx%d", f.width, f.height)
	}
	size := vec2{float32(g.width), float32(g.height)}
	s.set(g.panel, "set_size", size)
	layers, e := st.BitmapLayers("GFC_CtrlTheme_Bitmap_Control_Menu_Skin_Inner_Default")
	if e != nil {
		return e
	}
	plans, why, e := s.planLayers(layers, g.width, g.height, 0)
	if e != nil {
		return e
	}
	if why != "" {
		return fmt.Errorf("menu interior: %s", why)
	}
	bg, e := s.paintLayers(g.panel, plans, &SceneReport{})
	if e != nil {
		return e
	}
	s.set(g.panel, "move_child", bg, 0)
	s.set(sc, "set_position", vec2{float32(left), float32(top)})
	s.set(sc, "set_size", vec2{float32(g.width - left - right), float32(g.height - top - bottom)})
	for _, id := range g.rows {
		b := f.buttons[id]
		for _, q := range []struct {
			name      string
			highlight bool
		}{{"Default", false}, {"Select", true}} {
			layers, e := st.BitmapLayers("GFC_CtrlTheme_Bitmap_Control_Menu_Skin_TextItem_" + q.name)
			if e != nil {
				return e
			}
			if len(layers) == 0 {
				continue
			}
			plans, why, e := s.planLayers(layers, g.width-left-right, b.height, 0)
			if e != nil {
				return e
			}
			if why != "" {
				return fmt.Errorf("menu item %s: %s", q.name, why)
			}
			node, e := s.paintLayers(b.node, plans, &SceneReport{})
			if e != nil {
				return e
			}
			s.set(b.node, "move_child", node, 0)
			if q.highlight {
				b.highlight = node
				f.buttons[id] = b
				s.set(node, "hide")
			}
		}
		f.listen(s, b.node, "mouse_entered", func() { f.highlight(id, true) })
		f.listen(s, b.node, "mouse_exited", func() { f.highlight(id, false) })
	}
	for _, a := range arrows {
		slot := s.add(a.button, "Control")
		s.set(slot, "set_mouse_filter", 2)
		s.set(slot, "set_position", vec2{float32(g.width - left - right - m.ArrowColumn), 0})
		var faces [2]nodeRef
		for j, key := range []string{"Default", "Select"} {
			layers, e := st.MenuArrow(key)
			if e != nil {
				return e
			}
			plans, why, e := s.planLayers(layers, m.ArrowColumn, a.height, 0)
			if e != nil {
				return e
			}
			if why != "" {
				return fmt.Errorf("menu arrow: %s", why)
			}
			n, e := s.paintLayers(slot, plans, &SceneReport{})
			if e != nil {
				return e
			}
			faces[j] = n
		}
		s.set(faces[1], "hide")
		s.connectControl(a.button, "mouse_entered", faces[0], "hide")
		s.connectControl(a.button, "mouse_entered", faces[1], "show")
		s.connectControl(a.button, "mouse_exited", faces[1], "hide")
		s.connectControl(a.button, "mouse_exited", faces[0], "show")
	}
	border, e := m.BorderStyle.BitmapLayers("GFC_CtrlTheme_Bitmap_Control_Border_Skin_Full_Default")
	if e != nil {
		return e
	}
	borderPlan, why, e := s.planLayers(border, g.width, g.height, 0)
	if e != nil {
		return e
	}
	if why != "" {
		return fmt.Errorf("menu border: %s", why)
	}
	if _, e = s.paintLayers(g.panel, borderPlan, &SceneReport{}); e != nil {
		return e
	}
	if i > 0 {
		s.set(g.panel, "hide")
	}
	return s.err
}

func (f *FlyoutView) Key(event GroundEvent) bool {
	if event.Key == "" || f.menu == nil {
		return false
	}
	if !event.Pressed || f.sent {
		return true
	}
	s := scene{w: f.window}
	defer func() {
		if s.err != nil {
			f.keyError = s.err
		}
	}()
	group := &f.groups[f.active]
	choose := func(id int) {
		if f.selected >= 0 {
			f.highlight(f.selected, false)
		}
		f.selected = id
		if b, ok := f.buttons[id]; ok {
			f.highlight(id, true)
			s.set(f.groups[b.group].scroll, "ensure_control_visible", b.node)
		}
	}
	switch event.Key {
	case "KB_ESCAPE", "KB_LEFT":
		if f.active > 0 {
			anchor := group.anchor
			f.show(&s, 0)
			choose(anchor)
		} else if event.Key == "KB_ESCAPE" {
			f.sent = true
			f.reply(gfc.FlyoutReply{Serial: f.menu.Serial, Dismiss: true})
		}
	case "KB_UP", "KB_DOWN", "KB_HOME", "KB_END":
		if len(group.rows) == 0 {
			break
		}
		index := -1
		for j, id := range group.rows {
			if id == f.selected {
				index = j
				break
			}
		}
		switch event.Key {
		case "KB_UP":
			if index <= 0 {
				index = len(group.rows)
			}
			index--
		case "KB_DOWN":
			index = (index + 1) % len(group.rows)
		case "KB_HOME":
			index = 0
		case "KB_END":
			index = len(group.rows) - 1
		}
		choose(group.rows[index])
	case "KB_RETURN", "KB_NUMPADENTER", "KB_RIGHT":
		if f.selected < 0 {
			break
		}
		if sub := f.sub[f.selected]; sub > 0 {
			f.show(&s, sub)
			if s.err == nil && len(f.groups[sub].rows) > 0 {
				choose(f.groups[sub].rows[0])
			}
		} else if event.Key != "KB_RIGHT" {
			f.sent = true
			f.reply(gfc.FlyoutReply{Serial: f.menu.Serial, Ordinal: f.selected})
		}
	}
	return true
}

func (f *FlyoutView) highlight(id int, selected bool) {
	b, ok := f.buttons[id]
	if !ok {
		return
	}
	s := scene{w: f.window}
	a := f.metrics.Text
	if selected {
		a = f.metrics.SelectedText
	}
	if f.normal != f.selectedFace {
		face := f.normal
		if selected {
			face = f.selectedFace
		}
		s.styleFlyoutLabel(b.label, face)
	}
	if b.highlight != nil {
		s.set(b.highlight, "set_visible", selected)
	}
	s.set(b.label, "add_theme_color_override", "default_color", rgba{float32(a[0]) / 255, float32(a[1]) / 255, float32(a[2]) / 255, float32(a[3]) / 255})
	if s.err != nil {
		f.keyError = s.err
	}
}
