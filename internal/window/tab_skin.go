//go:build libgodot && linux && amd64 && cgo

package window

/*
#include <stdlib.h>
#include "font.h"
#include "scene.h"
#include "slider.h"
#include "tab_skin.h"
*/
import "C"

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"errors"
	"fmt"
	"image"
	"math"
	"runtime/cgo"
	"unsafe"
)

type tabHeader struct {
	frame, clip, caption, art nodeRef
}
type tabSkin struct {
	content                              []nodeRef
	id                                   uint64
	pages                                *tabPageControl
	tabs, bar, root, frameArt            nodeRef
	paint                                theme.TabPaint
	headers                              []tabHeader
	texts                                []string
	disabled                             []bool
	measured                             [][2][2]int
	geometry                             theme.TabGeometry
	size                                 [2]int
	nativeHeight                         int
	selected, hover, pressed             int
	arrowHover, arrowPress               int
	focused, inactive, dirty, calibrated bool
	report                               SceneReport
}

func (s *scene) emptyTabStyle(node nodeRef, name string, m [4]int) {
	if !s.checkNativeGuard() {
		return
	}
	raw := C.CString(name)
	defer C.free(unsafe.Pointer(raw))
	margins := [4]C.int{C.int(m[0]), C.int(m[1]), C.int(m[2]), C.int(m[3])}
	var fail C.x5_win_error
	if C.x5_tab_empty_style(s.w.native, unsafe.Pointer(node), raw, &margins[0], &fail) == 0 {
		s.err = errors.New(C.GoString(&fail.text[0]))
	}
}
func (s *scene) mountTabSkin(id uint64, p *tabPageControl, d *gfc.Dialog, token cgo.Handle) {
	if !s.checkNativeGuard() {
		return
	}
	paint, err := d.TabStyle.TopTabPaint()
	if err != nil {
		s.err = err
		return
	}
	v := &tabSkin{id: id, pages: p, tabs: p.node, bar: s.borrowedNode(p.node, "get_tab_bar"),
		paint: paint, size: [2]int{-1, -1}, selected: -2, hover: -1, pressed: -1, dirty: true}
	v.root = s.add(v.tabs, "Node2D")
	s.set(v.root, "set_draw_behind_parent", true)
	s.set(v.bar, "set_self_modulate", rgba{1, 1, 1, 0})
	s.set(v.tabs, "set_tab_alignment", 0)
	s.set(v.tabs, "add_theme_constant_override", "side_margin", 0)
	s.emptyTabStyle(v.tabs, "panel", [4]int{})
	s.emptyTabStyle(v.tabs, "tabbar_background", [4]int{})
	if !s.checkNativeGuard() {
		return
	}
	font, err := s.w.titleFont(paint.Fonts[0])
	if err != nil {
		s.err = err
		return
	}
	for _, node := range []nodeRef{v.tabs, v.bar} {
		if !s.checkNativeGuard() {
			return
		}
		s.set(node, "add_theme_font_override", "font", nodeRef(C.x5_font_ref(s.w.native, font.face.resource)))
		s.set(node, "add_theme_font_size_override", "font_size", paint.Fonts[0].Size)
		s.set(node, "add_theme_constant_override", "h_separation", 0)
		s.set(node, "add_theme_constant_override", "tab_separation", 0)
		for _, name := range []string{"tab_unselected", "tab_selected", "tab_hovered", "tab_disabled", "tab_focus"} {
			s.emptyTabStyle(node, name, [4]int{})
		}
	}
	for range p.slots {
		h := tabHeader{frame: s.add(v.root, "Control")}
		s.set(h.frame, "set_mouse_filter", 2)
		s.set(h.frame, "set_clip_contents", true)
		h.clip = s.add(h.frame, "Control")
		s.set(h.clip, "set_clip_contents", true)
		s.set(h.clip, "set_mouse_filter", 2)
		h.caption = s.add(h.clip, "RichTextLabel")
		s.set(h.caption, "set_mouse_filter", 2)
		v.headers = append(v.headers, h)
		v.texts = append(v.texts, "")
		v.disabled = append(v.disabled, false)
		v.measured = append(v.measured, [2][2]int{})
	}
	if !s.checkNativeGuard() {
		return
	}
	m := s.tree.tabMount
	if m.skins == nil {
		m.skins = make(map[uint64]*tabSkin)
	}
	m.skins[id] = v

	for _, name := range []string{"mouse_exited", "focus_entered", "focus_exited", "resized"} {
		signal := name
		h := cgo.NewHandle(func(string) {
			v.dirty = true
			if signal == "mouse_exited" {
				v.arrowHover, v.arrowPress = 0, 0
				v.hover = -1
				v.pressed = -1
			}
		})
		s.tree.textSignals = append(s.tree.textSignals, h)
		s.listenText(v.bar, signal, false, h)
		if !s.checkNativeGuard() {
			return
		}
	}
	if token != 0 {
		s.guardedNativeCall(func() error {
			if err := s.w.ensureControlPointer(); err != nil {
				return err
			}
			if !s.checkNativeGuard() {
				return s.err
			}
			var fail C.x5_win_error
			if C.x5_tab_pointer_listen(s.w.native, unsafe.Pointer(v.bar), C.uintptr_t(token), &fail) == 0 {
				return errors.New(C.GoString(&fail.text[0]))
			}
			return nil
		})
	}
}
func (m *tabMount) validTabSkin(s *scene, id uint64, tabs nodeRef, class func(nodeRef, string) bool) bool {
	v := m.skins[id]
	if v == nil || v.pages == nil || v.tabs != tabs || v.pages.node != tabs || !class(v.bar, "TabBar") || !class(v.root, "Node2D") ||
		s.borrowedNode(tabs, "get_tab_bar") != v.bar || s.borrowedNode(v.root, "get_parent") != tabs ||
		len(v.headers) != len(v.pages.slots) {
		return false
	}
	if v.size[0] >= 0 && (!class(v.frameArt, "Node2D") || s.borrowedNode(v.frameArt, "get_parent") != v.root) {
		return false
	}
	for _, h := range v.headers {
		if v.size[0] >= 0 && (!class(h.art, "Control") || s.borrowedNode(h.art, "get_parent") != h.frame) {
			return false
		}
		if !class(h.frame, "Control") || !class(h.clip, "Control") || !class(h.caption, "RichTextLabel") ||
			s.borrowedNode(h.frame, "get_parent") != v.root || s.borrowedNode(h.clip, "get_parent") != h.frame || s.borrowedNode(h.caption, "get_parent") != h.clip {
			return false
		}
	}
	return s.err == nil
}
func (v *tabSkin) pointer(target *signalTarget, op int, x, y float32) (bool, error) {
	if op != 1 && op != 2 && op != 4 {
		return false, nil
	}
	s := scene{w: target.tree.window, tree: target.tree}
	if err := v.refresh(&s); err != nil {
		return true, err
	}
	r := s.observedRect(v.tabs)
	pt := image.Pt(int(math.Floor(float64(x-r[0]))), int(math.Floor(float64(y-r[1]))))
	arrow := 0
	if pt.In(v.geometry.Arrows[0]) && v.geometry.First > 0 {
		arrow = -1
	}
	if pt.In(v.geometry.Arrows[1]) && v.geometry.First < v.geometry.LastFirst {
		arrow = 1
	}
	if arrow != v.arrowHover {
		v.arrowHover = arrow
		v.dirty = true
	}
	if op == 1 {
		v.arrowPress = arrow
	}
	if op == 4 {
		if arrow != 0 && v.arrowPress == arrow {
			v.geometry.First += arrow
			if v.geometry.First == 0 || v.geometry.First == v.geometry.LastFirst {
				v.arrowHover = 0
			}
		}
		v.arrowPress = 0
	}
	hit := v.geometry.Hit(pt.X, pt.Y, int(v.pages.shown))
	if hit != v.hover {
		v.hover = hit
		v.dirty = true
	}
	if op == 1 {
		v.pressed = hit
		v.dirty = true
		if hit >= 0 && !v.disabled[hit] {

			s.set(v.tabs, "set_current_tab", hit)
		}
	} else if op == 4 {
		v.pressed = -1
		v.dirty = true
	}
	return op != 2, s.err
}

func (v *tabSkin) refresh(s *scene) error {
	if v == nil {
		return nil
	}
	d, ok := s.tree.frame.Dialog(v.id)
	if !ok {
		return fmt.Errorf("source Tab owner %d retired", v.id)
	}
	size := s.observedRect(v.tabs)
	width, height := int(size[2]), int(size[3])
	if s.err != nil {
		return s.err
	}
	if (width <= 0 || height <= 0) && len(v.content) == 0 {
		return nil
	}
	selected := s.integer(v.tabs, "get_current_tab")
	focused := s.integer(v.bar, "has_focus") != 0
	inactive := s.integer(s.borrowedNode(v.tabs, "get_window"), "has_focus") == 0
	if s.err != nil {
		return s.err
	}
	dirty := v.dirty || v.size != [2]int{width, height} || selected != v.selected || focused != v.focused || inactive != v.inactive
	for i, slot := range v.pages.slots {
		if slot < 0 || slot >= len(d.Nodes) {
			return fmt.Errorf("invalid source Tab slot")
		}
		n := d.Nodes[slot]
		if n.Text != v.texts[i] || v.size[0] < 0 {
			for state := range 2 {
				font, err := s.w.titleFont(v.paint.Fonts[state])
				if err != nil {
					return err
				}
				s.setFaceCaption(font.probe, n.Text, 1, v.paint.Style)
				v.measured[i][state] = [2]int{s.integer(font.probe, "get_content_width"), s.integer(font.probe, "get_content_height")}
			}
			v.texts[i] = n.Text
			dirty = true
		}
		if n.Disabled != v.disabled[i] {
			v.disabled[i] = n.Disabled
			s.set(v.tabs, "set_tab_disabled", i, n.Disabled)
			dirty = true
		}
	}
	if len(v.content) > 0 {
		if err := v.fitTool(s, d, selected); err != nil {
			return err
		}
		if width <= 0 || height <= 0 {
			return nil
		}
	}
	if !dirty {
		return s.err
	}
	g, err := v.paint.Layout(width, height, selected, v.measured, v.geometry.First, selected != v.selected || width != v.size[0])
	if err != nil {
		return err
	}
	if !v.calibrated {

		var minimum C.float
		var fail C.x5_win_error
		if C.x5_tab_minimum_height(s.w.native, unsafe.Pointer(v.bar), &minimum, &fail) == 0 {
			return errors.New(C.GoString(&fail.text[0]))
		}
		m := float64(minimum)
		if math.Abs(m-math.Round(m)) > 0.001 || m < 0 {
			return fmt.Errorf("invalid native Tab minimum %v", m)
		}
		v.nativeHeight = int(math.Round(m))
		v.calibrated = true
	}
	if v.nativeHeight > g.Strip {
		return fmt.Errorf("source Tab strip %d cannot contain native minimum %d", g.Strip, v.nativeHeight)
	}
	if v.size[0] < 0 || g.Strip != v.geometry.Strip {
		padding := g.Strip - v.nativeHeight
		for _, node := range []nodeRef{v.tabs, v.bar} {
			for _, name := range []string{"tab_unselected", "tab_selected", "tab_hovered", "tab_disabled"} {
				s.emptyTabStyle(node, name, [4]int{0, 0, 0, padding})
			}
		}
	}

	if v.size != [2]int{width, height} || g.Client != v.geometry.Client || g.Strip != v.geometry.Strip {
		s.emptyTabStyle(v.tabs, "panel", [4]int{g.Client.Min.X, g.Client.Min.Y - g.Strip, width - g.Client.Max.X, height - g.Client.Max.Y})
	}
	v.geometry, v.size = g, [2]int{width, height}
	v.selected, v.focused, v.inactive = selected, focused, inactive
	v.dirty = false
	return v.paintNow(s)
}
func rectFromImage(r image.Rectangle) gfc.Rect {
	return gfc.Rect{X: int32(r.Min.X), Y: int32(r.Min.Y), Width: int32(r.Dx()), Height: int32(r.Dy())}
}

func (s *scene) cloneStyleMargins(node nodeRef, name string, mask uint32, margins [4]float32) {
	if mask == 0 || mask & ^uint32(15) != 0 {
		s.err = errors.Join(s.err, fmt.Errorf("invalid StyleBox margin mask"))
		return
	}
	for i, value := range margins {
		if mask&(1<<i) != 0 && (math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) || value < 0) {
			s.err = errors.Join(s.err, fmt.Errorf("invalid StyleBox margin"))
			return
		}
	}
	raw := C.CString(name)
	defer C.free(unsafe.Pointer(raw))
	values := [4]C.float{C.float(margins[0]), C.float(margins[1]), C.float(margins[2]), C.float(margins[3])}
	s.guardedNativeCall(func() error {
		var failure C.x5_win_error
		if C.x5_scene_clone_stylebox_margins(s.w.native, unsafe.Pointer(node), raw, C.uint(mask), &values[0], &failure) == 0 {
			return fmt.Errorf("project native %s margins: %s", name, C.GoString(&failure.text[0]))
		}
		return nil
	})
}

func (s *scene) styleMargins(node nodeRef, name string) (out [4]float32) {
	raw := C.CString(name)
	defer C.free(unsafe.Pointer(raw))
	var values [4]C.float
	s.guardedNativeCall(func() error {
		var failure C.x5_win_error
		if C.x5_scene_stylebox_margins(s.w.native, unsafe.Pointer(node), raw, &values[0], &failure) == 0 {
			return fmt.Errorf("read native %s margins: %s", name, C.GoString(&failure.text[0]))
		}
		return nil
	})
	for i := range out {
		out[i] = float32(values[i])
	}
	return out
}
