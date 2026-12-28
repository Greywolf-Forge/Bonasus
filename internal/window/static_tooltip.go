//go:build libgodot && linux && amd64 && cgo

package window

// #include "pointer.h"
import "C"

import (
	"errors"
	"fmt"
	"image"
	"math"
	"time"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type staticTipTarget struct {
	anchor        nodeRef
	popup         nodeRef
	screenContent nodeRef
	text          string
	style         theme.Style
	metrics       theme.StaticToolTipMetrics
}
type staticToolTips struct {
	formHelp           screenHelp
	targets            map[nodeRef]*staticTipTarget
	current            *staticTipTarget
	due, expires       time.Time
	surface            nodeRef
	point, ink, client image.Point
	size               image.Point
}

func (s *scene) mountStaticToolTip(content, label nodeRef, v gfc.ScreenWidget) error {
	if v.ToolTip == "" {
		return nil
	}
	metrics, e := v.ToolTipStyle.StaticToolTipMetrics()
	if e != nil {
		return e
	}

	s.set(label, "set_mouse_filter", 1)
	t := &s.tree.staticTips
	if t.targets == nil {
		t.targets = make(map[nodeRef]*staticTipTarget)
	}
	t.targets[label] = &staticTipTarget{screenContent: content, text: v.ToolTip, style: v.ToolTipStyle, metrics: metrics}
	return s.err
}

func (t *staticToolTips) bindControlHelp(s *scene, control nodeRef, owner theme.Style, text string) {
	if s.err != nil {
		return
	}
	if text == "" {
		delete(t.targets, control)
		return
	}
	if existing := t.targets[control]; existing != nil && existing.text == text {
		return
	}
	style, err := owner.StandardToolTip()
	if err != nil {
		s.err = err
		return
	}
	metrics, err := style.ControlToolTipMetrics()
	if err != nil {
		s.err = err
		return
	}
	if t.targets == nil {
		t.targets = make(map[nodeRef]*staticTipTarget)
	}
	target := &staticTipTarget{text: text, style: style, metrics: metrics}
	if s.integer(control, "is_class", "OptionButton") != 0 {
		target.popup = s.borrowedNode(control, "get_popup")
	}
	t.targets[control] = target
	if s.integer(control, "get_mouse_filter") == 2 {
		s.set(control, "set_mouse_filter", 1)
	}
}

func cursorToolTipOrigin(point, ink, tip, client image.Point) image.Point {
	x, y := point.X-1, point.Y+ink.Y+1
	right := point.X + ink.X
	if client.X-x < tip.X && x > client.X-1-right {
		x = right + 1 - tip.X
	}
	if client.Y-y < tip.Y && point.Y-1 > client.Y-y {
		y = point.Y - 1 - tip.Y
	}
	return image.Pt(max(0, min(x, client.X-tip.X)), max(0, min(y, client.Y-tip.Y)))
}

func widgetToolTipOrigin(point, extent, tip, client image.Point) image.Point {
	left, right := point.X-1, point.X+extent.X+1
	x := left - tip.X
	if x < 0 && client.X-right > left {
		x = right
	}
	y := point.Y - 1
	if y+tip.Y > client.Y && y > client.Y-point.Y-extent.Y-1 {
		y = point.Y + extent.Y + 1 - tip.Y
	}
	return image.Pt(max(0, min(x, client.X-tip.X)), max(0, min(y, client.Y-tip.Y)))
}

func (t *staticToolTips) hide(w *Window) error {
	surface := t.surface
	t.surface = nil
	t.client = image.Point{}
	t.expires = time.Time{}
	return w.destroySceneNode(surface)
}

func (w *Window) advanceStaticToolTip(now time.Time) error {

	if menu := w.menuScrollOwner; menu.alive() {
		if err := menu.staticTips.advance(&scene{w: w, tree: menu}, menu.root, now); err != nil {
			return err
		}
	}
	tree := w.gui
	if !tree.alive() {
		return nil
	}
	if err := tree.staticTips.advance(&scene{w: w, tree: tree}, tree.root, now); err != nil {
		return err
	}
	if popup := tree.popup; popup.alive() {

		s := scene{w: w, tree: popup}
		var area gfc.HelpArea
		for _, h := range tree.help {
			if h != nil && h.area.Visible && h.area.Local[0] != 0 && h.local == nil {
				area = h.area
				break
			}
		}
		help := &popup.staticTips.formHelp
		if help.area != area {
			if err := help.bindLocal(&s, area); err != nil {
				return err
			}
			help.area = area
		}
		return popup.staticTips.advance(&s, popup.root, now)
	}
	return nil
}

func (t *staticToolTips) advance(s *scene, root nodeRef, now time.Time) error {
	if len(t.targets) == 0 && t.current == nil {
		return nil
	}
	var raw unsafe.Pointer
	var failure C.x5_win_error
	if C.x5_hover_control(s.w.native, unsafe.Pointer(root), &raw, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	var target *staticTipTarget
	for node := nodeRef(raw); node != nil && node != root; node = s.nodeParent(node) {
		if target = t.targets[node]; target != nil {

			menu := target.popup

			if p := s.w.pullDown; menu == nil && p != nil && !p.retired {
				if b := s.w.currentPullDown(p.button); b != nil && b.node == node {
					menu = p.menu
				}
			}
			if menu != nil && s.integer(menu, "is_visible") != 0 {
				target = nil
			}
			break
		}
	}
	if s.err != nil {
		return s.err
	}
	if target != t.current {
		if err := errors.Join(t.hide(s.w), s.tree.nativeError()); err != nil {
			return err
		}
		t.current = target
		if target != nil {
			t.due = now.Add(time.Duration(target.metrics.ShowDelay) * time.Millisecond)
		}
	}
	if target == nil {
		return nil
	}
	if !t.expires.IsZero() && !now.Before(t.expires) {
		return t.hide(s.w)
	}
	if t.surface == nil && (t.due.IsZero() || now.Before(t.due)) {
		return nil
	}
	extent := s.observedRect(root)
	if s.err != nil {
		return s.err
	}
	client := image.Pt(int(extent[2]), int(extent[3]))
	if t.surface == nil {
		if target.anchor == nil {
			cursor, ok, e := s.w.ObserveCursor()
			if e != nil || !ok {
				return e
			}
			obs, e := s.w.ObserveExtent(nil)
			if e != nil {
				return e
			}
			vx, vy, ok := obs.PhysicalToViewport(float64(cursor.Point.X), float64(cursor.Point.Y))
			if !ok {
				return nil
			}
			ink := cursor.Ink.Size()
			iw, ih, ok := obs.PhysicalSizeToViewport(ink.X, ink.Y)
			if !ok {
				return nil
			}

			t.point = image.Pt(int(math.Round(vx)), int(math.Round(vy)))
			t.ink = image.Pt(iw, ih)
		}
		parent := root
		if target.screenContent != nil {
			parent = target.screenContent
		}
		surface, size, e := s.drawStaticToolTip(parent, target)
		if e != nil {
			return e
		}
		if !s.checkNativeGuard() {
			return s.err
		}
		t.surface, t.size = surface, size

		if m := s.tree.tabMount; m != nil && m.modal != nil && s.integer(m.modal, "is_ancestor_of", nodeRef(raw)) != 0 {
			s.set(surface, "set_z_index", 1)
		}
		t.due = time.Time{}
		if target.metrics.HideDelay > 0 {
			t.expires = now.Add(time.Duration(target.metrics.HideDelay) * time.Millisecond)
		}
	}
	place := cursorToolTipOrigin
	if target.anchor != nil {
		bounds := s.observedRect(target.anchor)
		point, ink := image.Pt(int(bounds[0]), int(bounds[1])), image.Pt(int(bounds[2]), int(bounds[3]))
		if t.point != point || t.ink != ink {
			t.client = image.Point{}
		}
		t.point, t.ink = point, ink
		place = widgetToolTipOrigin
	}
	if client != t.client {
		p := place(t.point, t.ink, t.size, client)
		s.set(t.surface, "set_global_position", vec2{float32(p.X), float32(p.Y)})
		if !s.checkNativeGuard() {
			return s.err
		}
		t.client = client
	}
	return s.err
}

func (s *scene) drawStaticToolTip(root nodeRef, target *staticTipTarget) (surface nodeRef, size image.Point, err error) {
	m := target.metrics
	font, err := s.w.titleFont(m.Face)
	if err != nil {
		return nil, size, err
	}
	surface = s.add(root, "Control")
	created := surface
	defer func() {
		if err != nil {
			s.w.destroySceneNode(created)
		}
	}()
	s.set(surface, "set_mouse_filter", 2)
	s.set(surface, "set_clip_contents", true)
	label := s.titleLabel(surface, &font.face)
	s.setFaceCaption(label, target.text, 1, target.style)
	norm := func(c [4]uint8) rgba {
		return rgba{float32(c[0]) / 255, float32(c[1]) / 255, float32(c[2]) / 255, float32(c[3]) / 255}
	}
	s.set(label, "add_theme_color_override", "default_color", norm(m.Foreground))
	if m.ShadowDraw {
		s.set(label, "add_theme_color_override", "font_shadow_color", norm(m.Shadow))
		s.set(label, "add_theme_constant_override", "shadow_offset_x", 1)
		s.set(label, "add_theme_constant_override", "shadow_offset_y", 1)
	} else {
		s.set(label, "add_theme_color_override", "font_shadow_color", rgba{})
	}
	dx, dy := m.Margin[0]+m.Margin[2], m.Margin[1]+m.Margin[3]
	width := s.integer(label, "get_content_width")
	if m.MaxWidth > 0 && width+dx > m.MaxWidth {
		width = max(1, m.MaxWidth-dx)
		s.set(label, "set_autowrap_mode", 3)
	}
	s.set(label, "set_size", vec2{float32(width), 0})
	height := s.integer(label, "get_content_height")
	size = image.Pt(width+dx, height+dy)
	if m.MaxHeight > 0 {
		size.Y = min(size.Y, m.MaxHeight)
	}
	if s.err != nil {
		return nil, size, s.err
	}
	s.set(surface, "set_size", vec2{float32(size.X), float32(size.Y)})
	s.set(label, "set_position", vec2{float32(m.Margin[0]), float32(m.Margin[1])})

	for index, key := range []string{"Inner", "Border"} {
		layers, e := target.style.BitmapLayers("GFC_CtrlTheme_Bitmap_Control_ToolTip_Skin_" + key + "_Default")
		if e != nil {
			return nil, size, e
		}
		plans, why, e := s.planLayers(layers, size.X, size.Y, 0)
		if e != nil {
			return nil, size, e
		}
		if why != "" {
			return nil, size, fmt.Errorf("tooltip %s: %s", key, why)
		}
		if len(plans) == 0 {
			continue
		}
		art, e := s.paintLayers(surface, plans, &SceneReport{})
		if e != nil {
			return nil, size, e
		}
		s.set(surface, "move_child", art, index)
	}
	return surface, size, s.err
}
