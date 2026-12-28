//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "scene.h"
#include "texture.h"
#include "font.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"fmt"
	"runtime/cgo"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type comboPopupSkin struct {
	menu, panel, box, scroll, content, frame nodeRef
	panelStyle, hoverStyle                   nodeRef
	blankHover, activeHover                  nodeRef
	inner, border                            *resizeThemePaint
	table                                    theme.Style
	vertical                                 nodeRef
	scrollOwner                              func() *DialogTree
	scrollHandle                             cgo.Handle
	client                                   *tabScrollClient
	mountingBar                              bool
	limits                                   theme.ComboPopupLimits
	anchorTop, anchorBottom, viewport        int
	placing                                  bool
	pendingHeight                            float32
	pointerScroll                            bool
	pointerOrigin                            int
	metrics                                  theme.ComboTextMetrics
	font                                     *titleFont
	text                                     [4]theme.ComboPopupItemPaint
	margins                                  [4]int
	count                                    int
	selected                                 theme.PanelLayer
	selectionTexture                         SceneTexture
	hoverMargins                             [4]int
	rect                                     gfc.Rect
}

func (s *scene) singleInternalChild(parent nodeRef, class string) nodeRef {
	var found nodeRef
	count := s.integer(parent, "get_child_count", true)
	for i := 0; i < count && s.err == nil; i++ {
		var out unsafe.Pointer
		var failure C.x5_win_error
		if C.x5_scene_borrow_internal_child(s.w.native, unsafe.Pointer(parent), C.int64_t(i), &out, &failure) == 0 {
			s.err = fmt.Errorf("read internal %s child: %s", class, C.GoString(&failure.text[0]))
			return nil
		}
		n := nodeRef(out)
		if s.integer(n, "is_class", class) != 0 {
			if found != nil {
				s.err = fmt.Errorf("ambiguous internal %s children", class)
				return nil
			}
			found = n
		}
	}
	if found == nil && s.err == nil {
		s.err = fmt.Errorf("missing internal %s child", class)
	}
	return found
}

func (s *scene) popupStylebox(menu nodeRef, key string, texture *cachedTexture, region [4]int32, content, margins [4]int, color [4]uint8) (nodeRef, error) {
	var cbox, cm, tm [4]C.int32_t
	var rgba [4]C.float
	for i := range 4 {
		cbox[i] = C.int32_t(region[i])
		cm[i] = C.int32_t(content[i])
		tm[i] = C.int32_t(margins[i])
		rgba[i] = C.float(float32(color[i]) / 255)
	}
	var tex *C.x5_texture
	if texture != nil {
		tex = texture.ref
	}
	name := C.CString(key)
	defer C.free(unsafe.Pointer(name))
	var object unsafe.Pointer
	var failure C.x5_win_error
	if C.x5_popup_stylebox(s.w.native, unsafe.Pointer(menu), name, tex, &cbox[0], &cm[0], &tm[0], &rgba[0], &object, &failure) == 0 {
		return nil, errors.New(C.GoString(&failure.text[0]))
	}
	return nodeRef(object), nil
}

func (s *scene) popupStyleboxIs(menu nodeRef, key string, expected nodeRef) bool {
	if expected == nil || s.err != nil {
		return false
	}
	name := C.CString(key)
	defer C.free(unsafe.Pointer(name))
	var matches C.int
	var failure C.x5_win_error
	if C.x5_popup_stylebox_is(s.w.native, unsafe.Pointer(menu), name, unsafe.Pointer(expected), &matches, &failure) == 0 {
		s.err = errors.New(C.GoString(&failure.text[0]))
		return false
	}
	return matches != 0
}

func (s *scene) popupPlainTextItem(menu nodeRef, index int) bool {
	if s.integer(menu, "is_item_separator", index) != 0 || s.integer(menu, "get_item_indent", index) != 0 ||
		s.integer(menu, "get_item_multistate_max", index) != 0 || s.err != nil {
		return false
	}
	var present C.int
	var failure C.x5_win_error
	if C.x5_popup_item_has_icon(s.w.native, unsafe.Pointer(menu), C.int64_t(index), &present, &failure) == 0 {
		s.err = errors.New(C.GoString(&failure.text[0]))
		return false
	}
	return present == 0
}

func comboPopupTextureRegion(layer theme.PanelLayer, width, height int32) ([4]int32, error) {
	if layer.Columns != 1 || layer.Rows != 1 || layer.Column != 0 || layer.Row != 0 ||
		layer.Indent != [4]int{} || layer.Center != theme.BitmapScale || layer.Sides != theme.BitmapScale ||
		layer.Clip != theme.ClipCut || layer.HiddenSides || layer.Add || layer.Overwrite || layer.SignedRGB ||
		layer.EmptyLeft || layer.EmptyRight || layer.Margin[1] != 0 || layer.Margin[3] != 0 ||
		layer.Margin[0] < 0 || layer.Margin[2] < 0 ||
		int64(width) <= int64(layer.Margin[0])+int64(layer.Margin[2]) || height <= 0 {
		return [4]int32{}, fmt.Errorf("Combo popup selection requires one nonshrinking scale layer")
	}
	return [4]int32{0, 0, width, height}, nil
}

func popupTextColor(color [4]uint8, useAlpha bool) rgba {
	if !useAlpha {
		color[3] = 255
	}
	return rgba{float32(color[0]) / 255, float32(color[1]) / 255, float32(color[2]) / 255, float32(color[3]) / 255}
}

func (p *comboPopupSkin) bind(anchor func() nodeRef, observe func(nodeRef, string, func(*scene) error), refresh, draw func(*scene) error) {
	if p.limits.Ordinary {

		observe(p.menu, "about_to_popup", func(s *scene) error {
			if s.integer(p.menu, "is_embedded") == 0 {
				return s.err
			}
			node := anchor()
			if node == nil {
				return errors.New("Combo popup lost its anchor")
			}
			rect := s.observedRect(node)
			if s.err != nil {
				return s.err
			}
			extent, err := s.w.ObserveExtent(nil)
			if err != nil {
				return err
			}
			width := min(rect[2], extent.Rect[2])
			if width < 1 || extent.Rect[3] < 1 {
				return errors.New("Combo popup has no visible allocation")
			}
			p.anchorTop, p.anchorBottom, p.viewport = int(rect[1]), int(rect[1]+rect[3]), int(extent.Rect[3])
			height := p.limits.PageHeight(p.viewport, p.anchorTop, p.anchorBottom, p.rowHeight(), p.margins[1]+p.margins[3])
			if height < 1 {
				return errors.New("Combo popup has no usable page")
			}
			s.set(p.menu, "set_max_size", vec2{width, float32(height)})
			return s.err
		})
	}
	observe(p.menu, "visibility_changed", func(s *scene) error {
		p.pointerScroll = false
		p.placing = p.viewport > 0 && s.integer(p.menu, "is_visible") != 0
		return refresh(s)
	})

	observe(p.scroll, "gui_input", func(s *scene) error {
		if p.vertical != nil && !p.pointerScroll {
			p.pointerOrigin = s.integer(p.scroll, "get_v_scroll")
			p.pointerScroll = true
		}
		return s.err
	})
	observe(p.menu, "id_focused", p.revealRow)
	observe(p.panel, "resized", refresh)
	observe(p.content, "resized", refresh)

	refreshLayout := func(s *scene, painting bool) error {
		if err := p.refresh(s, true, painting); err != nil {
			return err
		}
		if p.vertical != nil && !p.mountingBar {
			return p.refreshScroll(s, painting)
		}
		return s.err
	}
	observe(p.scroll, "sort_children", func(s *scene) error {
		if err := refreshLayout(s, false); err != nil {
			return err
		}
		return p.refreshPointerRow(s)
	})
	observe(p.content, "draw", func(s *scene) error {
		if err := refreshLayout(s, true); err != nil {
			return err
		}
		return draw(s)
	})
}

func (p *comboPopupSkin) refreshPointerRow(s *scene) error {
	if !p.pointerScroll {
		return nil
	}
	p.pointerScroll = false
	if s.integer(p.menu, "is_visible") == 0 || s.integer(p.scroll, "get_v_scroll") == p.pointerOrigin {
		return s.err
	}
	r, body := s.observedRect(p.scroll), s.observedRect(p.content)
	at := s.vector2(p.menu, "get_mouse_position")
	if at.X < body[0] || at.X >= body[0]+body[2] || at.Y < r[1] || at.Y >= r[1]+r[3] || at.Y < body[1] || at.Y >= body[1]+body[3] {
		return s.err
	}
	h := p.rowHeight()
	if h <= 0 {
		return errors.New("Combo popup has no positive text row height")
	}
	index := int(at.Y-body[1]) / h
	if index >= p.count {
		return s.err
	}
	if s.integer(p.menu, "is_item_disabled", index) != 0 {
		index = -1
	}
	if index == s.integer(p.menu, "get_focused_item") {
		return s.err
	}
	offset := s.real(p.vertical, "get_value")
	s.set(p.menu, "set_focused_item", index)
	if s.real(p.vertical, "get_value") != offset {
		s.set(p.vertical, "set_value", offset)
	}
	return s.err
}

func (p *comboPopupSkin) rowHeight() int {
	m, t := p.metrics.ContentMargin, p.metrics.TextMargin
	return int(p.font.metrics.Height()) + m[1] + m[3] + t[1] + t[3]
}

func (p *comboPopupSkin) revealRow(s *scene) error {
	p.pointerScroll = false
	if p.vertical == nil || s.integer(p.menu, "is_visible") == 0 || s.integer(p.vertical, "is_visible_in_tree") == 0 {
		return s.err
	}
	index := s.integer(p.menu, "get_focused_item")
	if index < 0 || index >= p.count {
		return s.err
	}
	h := p.rowHeight()
	page := int(s.real(p.vertical, "get_page"))
	if h <= 0 || h > page {
		return s.err
	}
	origin := s.integer(p.scroll, "get_v_scroll")
	top := index * h
	if top < origin {
		s.set(p.scroll, "set_v_scroll", top)
	} else if bottom := top + h; bottom > origin+page {
		s.set(p.scroll, "set_v_scroll", bottom-page)
	}
	return s.err
}

func (p *comboPopupSkin) drawText(s *scene, count int, text func(int) string) error {
	if s.integer(p.menu, "is_visible") == 0 {
		return s.err
	}

	body := s.observedRect(p.content)
	if s.err != nil || int(body[2]) <= 0 || int(body[3]) <= 0 {
		return s.err
	}
	if count != p.count || s.integer(p.menu, "get_item_count") != p.count {
		return errors.Join(s.err, errors.New("Combo popup changed rows during draw"))
	}
	focus := s.integer(p.menu, "get_focused_item")
	if s.err != nil {
		return s.err
	}
	m, t := p.metrics.ContentMargin, p.metrics.TextMargin
	h := p.rowHeight()
	if h <= 0 {
		return errors.New("Combo popup has no positive text row height")
	}
	x, y := m[0]+t[0], m[1]+t[1]+int(p.font.metrics.Ascent)
	font := nodeRef(C.x5_font_ref(s.w.native, p.font.face.resource))
	for i := range count {
		item := text(i)
		if item == "" {
			continue
		}

		state := 0
		if s.integer(p.menu, "is_item_disabled", i) != 0 {
			state = 2
		}
		if focus == i {
			state++
		}
		paint := p.text[state]
		draw := func(offset int, ink rgba) {
			pos := vec2{float32(x + offset), float32(y + i*h + offset)}
			s.set(p.content, "draw_string", font, pos, item, 0, float64(-1), paint.Caption.Face.Size, ink)
		}
		if paint.Caption.ShadowDraw {
			draw(1, popupTextColor(paint.Caption.Shadow, paint.ShadowUsesColorAlpha))
		}
		draw(0, popupTextColor(paint.Caption.Foreground, paint.TextUsesColorAlpha))
		if s.err != nil {
			return s.err
		}
	}
	return nil
}

func (s *scene) mountComboPopup(menu nodeRef, style theme.Style, count int) (*comboPopupSkin, error) {
	if s.integer(menu, "is_class", "PopupMenu") == 0 {
		return nil, errors.New("Combo lost its PopupMenu")
	}
	metrics, err := style.ComboPopupTextMetrics()
	if err != nil {
		return nil, err
	}
	if metrics.ContentMargin[1]+metrics.TextMargin[1] != metrics.ContentMargin[3]+metrics.TextMargin[3] {
		return nil, errors.New("Combo popup native rows require symmetric vertical text insets")
	}
	if metrics.Fonts[0] != metrics.Fonts[1] {
		return nil, errors.New("Combo popup requires equal ordinary/selected faces for native rows")
	}
	paints := [4]theme.ComboPopupItemPaint{}
	for i := range paints {
		paints[i], err = style.ComboPopupPaint(i&2 != 0, i&1 != 0)
		if err != nil {
			return nil, err
		}
	}
	if len(paints[0].Layers) != 0 || len(paints[2].Layers) != 0 || len(paints[1].Layers) != 1 {
		return nil, errors.New("Combo popup native rows require empty ordinary skins and one selected layer")
	}
	table, err := style.ComboPopupTable()
	if err != nil {
		return nil, err
	}
	tm, err := table.TableMetrics()
	if err != nil {
		return nil, err
	}
	inner, pending, err := table.TableInnerLayers(false)
	if err != nil {
		return nil, err
	}
	if pending != "" {
		return nil, fmt.Errorf("Combo popup inner: %s", pending)
	}
	outer, err := table.TableOuterBorder()
	if err != nil {
		return nil, err
	}
	font, err := s.w.titleFont(metrics.Fonts[0])
	if err != nil {
		return nil, err
	}
	layer := paints[1].Layers[0]
	tex, err := s.w.themeImage(layer)
	if err != nil {
		return nil, err
	}
	region, err := comboPopupTextureRegion(layer, int32(tex.info.Width), int32(tex.info.Height))
	if err != nil {
		return nil, err
	}
	p := &comboPopupSkin{table: table, font: font, text: paints, menu: menu, metrics: metrics, margins: tm.Border, selected: layer, selectionTexture: tex.info, hoverMargins: layer.Margin}
	p.limits, err = style.ComboPopupLimits()
	if err != nil {
		return nil, err
	}
	s.set(menu, "set_prefer_native_menu", false)
	s.set(menu, "set_hide_on_item_selection", true)
	s.set(menu, "set_hide_on_checkable_item_selection", true)
	if s.integer(menu, "is_native_menu") != 0 {
		return nil, errors.New("source Combo popup cannot skin a system menu")
	}
	if err := p.bindItems(s, count); err != nil {
		return nil, err
	}
	s.set(menu, "begin_bulk_theme_override")
	p.panelStyle, err = s.popupStylebox(menu, "panel", nil, [4]int32{}, tm.Border, [4]int{}, [4]uint8{})
	if err == nil {
		p.hoverStyle, err = s.popupStylebox(menu, "gfc_combo_selected", &tex, region, [4]int{}, layer.Margin, layer.Modulate)
	}
	if err != nil {
		s.set(menu, "end_bulk_theme_override")
		return nil, err
	}
	p.blankHover, err = s.popupStylebox(menu, "gfc_combo_empty", nil, [4]int32{}, [4]int{}, [4]int{}, [4]uint8{})
	if err != nil {
		s.set(menu, "end_bulk_theme_override")
		return nil, err
	}
	p.activeHover = p.blankHover
	s.set(menu, "add_theme_stylebox_override", "hover", p.activeHover)
	s.set(menu, "add_theme_font_override", "font", nodeRef(C.x5_font_ref(s.w.native, font.face.resource)))
	s.set(menu, "add_theme_font_size_override", "font_size", metrics.Fonts[0].Size)

	for _, key := range []string{"font_color", "font_hover_color", "font_disabled_color", "font_outline_color"} {
		s.set(menu, "add_theme_color_override", key, rgba{})
	}
	s.set(menu, "add_theme_constant_override", "outline_size", 0)
	s.set(menu, "add_theme_constant_override", "item_start_padding", metrics.ContentMargin[0]+metrics.TextMargin[0])
	s.set(menu, "add_theme_constant_override", "item_end_padding", metrics.ContentMargin[2]+metrics.TextMargin[2])
	s.set(menu, "add_theme_constant_override", "h_separation", 0)
	s.set(menu, "add_theme_constant_override", "v_separation", metrics.ContentMargin[1]+metrics.TextMargin[1]+metrics.ContentMargin[3]+metrics.TextMargin[3])
	s.set(menu, "end_bulk_theme_override")
	s.set(menu, "set_default_canvas_item_texture_filter", 0)
	p.panel = s.singleInternalChild(menu, "PanelContainer")
	p.box = s.singleInternalChild(p.panel, "VBoxContainer")
	p.scroll = s.singleInternalChild(p.box, "ScrollContainer")
	p.content = s.singleInternalChild(p.scroll, "PopupMenuItems")
	if s.err != nil {
		return nil, s.err
	}

	p.frame = s.add(p.panel, "Node2D")
	s.set(p.frame, "set_draw_behind_parent", true)
	p.inner, err = s.newResizeThemePaint(p.frame, inner, gfc.Rect{}, 0)
	if err == nil {
		p.border, err = s.newResizeThemePaint(p.frame, outer, gfc.Rect{}, 0)
	}
	if err != nil {
		return nil, err
	}
	if s.err == nil {
		p.bindScrollOwner(s)
	}
	return p, s.err
}

func (p *comboPopupSkin) bindItems(s *scene, count int) error {
	if s.integer(p.menu, "get_item_count") != count {
		return errors.Join(s.err, errors.New("Combo popup item inventory differs"))
	}
	for i := range count {

		if !s.popupPlainTextItem(p.menu, i) {
			return errors.Join(s.err, errors.New("Combo popup adapter requires plain text items"))
		}
		s.set(p.menu, "set_item_as_radio_checkable", i, false)
	}
	p.count = count
	return s.err
}

func (p *comboPopupSkin) selectionMargins(width int) ([4]int, bool) {
	m := p.selected.Margin
	if width <= 0 {
		return m, false
	}
	parts := bitmapAxis(int(p.selectionTexture.Width), width, m[0], m[2], p.selected.Clip)
	m[0], m[2] = parts[0].srcSize, parts[2].srcSize
	return m, m[0] >= 0 && m[2] >= 0
}

func (p *comboPopupSkin) refresh(s *scene, layoutPass, painting bool) error {
	body := s.observedRect(p.content)
	visible := s.integer(p.menu, "is_visible") != 0
	if s.err != nil {
		return s.err
	}
	target := p.blankHover
	margins, supported := p.selectionMargins(int(body[2]))
	if supported {
		if margins != p.hoverMargins {

			if !s.popupStyleboxIs(p.menu, "gfc_combo_selected", p.hoverStyle) {
				return errors.Join(s.err, errors.New("Combo popup lost selected style"))
			}
			for _, side := range [...]int{0, 2} {
				if margins[side] != p.hoverMargins[side] {
					p.hoverMargins[side] = margins[side]
					s.set(p.hoverStyle, "set_texture_margin", side, float64(margins[side]))
					if s.err != nil {
						return s.err
					}
				}
			}
		}
		target = p.hoverStyle
	}
	if p.activeHover != target {
		p.activeHover = target
		s.set(p.menu, "add_theme_stylebox_override", "hover", target)
		if s.err != nil {
			return s.err
		}
	}

	if painting && visible && int(body[2]) != 0 && !supported {
		s.set(p.menu, "hide")
		return errors.Join(s.err, fmt.Errorf("Combo popup selected row has an inverted ClipCut cap: width=%g source=%d margins=%v", body[2], p.selectionTexture.Width, p.selected.Margin))
	}
	if !visible {
		p.pendingHeight = 0
		s.w.hidePopupBar(p.client)
		return s.err
	}
	if s.integer(p.menu, "is_native_menu") != 0 {
		return errors.New("Combo popup changed to a system menu")
	}

	if layoutPass && p.vertical == nil {
		bar := s.borrowedNode(p.scroll, "get_v_scroll_bar")
		if s.err != nil {
			return s.err
		}
		if bar == nil {
			return errors.New("Combo popup lost its vertical scrollbar")
		}
		if s.integer(bar, "is_visible_in_tree") != 0 {
			m, err := p.table.TableScrollMetrics()
			if err != nil {
				return err
			}
			if m.Scroll[0] <= 0 {
				return errors.New("Combo popup overflow requires a positive vertical bar width")
			}
			p.vertical = bar
			s.projectScrollBarCross(bar, 1, m.Scroll[0])
			s.set(bar, "set_custom_minimum_size", vec2{float32(m.Scroll[0]), 0})
		}
	}
	rect := s.observedRect(p.panel)
	if s.err != nil {
		return s.err
	}
	whole := gfc.Rect{Width: int32(rect[2]), Height: int32(rect[3])}
	m := p.margins
	inner := gfc.Rect{X: int32(m[0]), Y: int32(m[1]), Width: max(0, whole.Width-int32(m[0]+m[2])), Height: max(0, whole.Height-int32(m[1]+m[3]))}
	if whole.Width > 0 && whole.Height > 0 {
		if err := p.inner.update(s, inner); err != nil {
			return err
		}
		if err := p.border.update(s, whole); err != nil {
			return err
		}
		s.set(p.inner.root, "set_visible", true)
		s.set(p.border.root, "set_visible", true)
		previous := p.rect
		p.rect = whole
		place := p.viewport > 0 && (p.placing || whole.Height != previous.Height)
		p.placing = false
		if (place || previous.Width > 0 && (whole.Width > previous.Width || whole.Height > previous.Height)) &&
			s.integer(p.menu, "is_embedded") != 0 {

			extent, err := s.w.ObserveExtent(nil)
			if err != nil {
				return err
			}
			at := s.vector2(p.panel, "get_screen_position")
			fit := func(v, size, limit float32) float32 {
				return max(0, min(v, limit-size))
			}
			x, y := fit(at.X, rect[2], extent.Rect[2]), fit(at.Y, rect[3], extent.Rect[3])
			if place {
				y = float32(p.limits.Top(int(extent.Rect[3]), p.anchorTop, p.anchorBottom, int(whole.Height), m[1]+m[3]))
			}
			if x != at.X || y != at.Y {
				s.set(p.menu, "set_position", vec2{x - rect[0], y - rect[1]})
			}
		}
	}
	return s.err
}

func (p *comboPopupSkin) valid(s *scene, class func(nodeRef, string) bool) bool {
	if p == nil || !class(p.menu, "PopupMenu") || !class(p.panel, "PanelContainer") ||
		!class(p.box, "VBoxContainer") || !class(p.scroll, "ScrollContainer") ||
		!class(p.content, "PopupMenuItems") || !class(p.frame, "Node2D") ||
		p.inner == nil || p.border == nil || !class(p.inner.root, "Control") || !class(p.border.root, "Control") {
		return false
	}
	for _, pair := range [][2]nodeRef{{p.panel, p.menu}, {p.box, p.panel}, {p.scroll, p.box}, {p.content, p.scroll}, {p.frame, p.panel}, {p.inner.root, p.frame}, {p.border.root, p.frame}} {
		if s.borrowedNode(pair[0], "get_parent") != pair[1] {
			return false
		}
	}
	if p.vertical != nil && (!class(p.vertical, "VScrollBar") || s.borrowedNode(p.scroll, "get_v_scroll_bar") != p.vertical) {
		return false
	}
	if c := p.client; c != nil && (c.popup != p || c.owner == nil || c.owner.viewport != p.scroll ||
		c.owner.content != p.content || c.bars[1] != p.vertical || !c.configured || !c.checkChildren(s)) {
		return false
	}
	if !s.popupStyleboxIs(p.menu, "panel", p.panelStyle) || !s.popupStyleboxIs(p.menu, "gfc_combo_selected", p.hoverStyle) ||
		!s.popupStyleboxIs(p.menu, "gfc_combo_empty", p.blankHover) ||
		!s.popupStyleboxIs(p.menu, "hover", p.activeHover) ||
		s.integer(p.menu, "get_item_count") != p.count || s.integer(p.menu, "is_native_menu") != 0 {
		return false
	}
	for i := 0; i < p.count; i++ {
		if !s.popupPlainTextItem(p.menu, i) || s.integer(p.menu, "is_item_radio_checkable", i) != 0 {
			return false
		}
	}
	return s.err == nil
}

func (p *comboPopupSkin) bindScrollOwner(s *scene) {
	w := s.w
	var handles *[]cgo.Handle
	switch {
	case w.pullDown != nil && w.pullDown.menu == p.menu:
		owner := w.pullDown
		handles = &owner.notices
		p.scrollOwner = func() *DialogTree {
			if owner.check() != nil {
				return nil
			}
			if owner.button.form != nil {
				return owner.button.form
			}
			return w.gui
		}
	case s.tree != nil && s.tree.tabMount != nil:
		m := s.tree.tabMount
		handles = &s.tree.textSignals
		p.scrollOwner = func() *DialogTree {
			if t := w.gui; t.alive() && t.tabMount == m && t.inputError == nil {
				return t
			}
			return nil
		}
	case w.menuScrollOwner.alive():
		owner := w.menuScrollOwner
		handles = &owner.textSignals
		p.scrollOwner = func() *DialogTree {
			if w.menuScrollOwner == owner && owner.alive() && owner.inputError == nil {
				return owner
			}
			return nil
		}
	default:
		return
	}
	p.scrollHandle = cgo.NewHandle(func(event GroundEvent) {
		c := p.client
		t := p.scrollOwner()
		if t == nil || c == nil || !c.ready || !c.presence.Vertical {
			return
		}
		b := c.presentation[1]
		err := c.pointer(b.hit, b, event)

		if press := w.staticScrollPress; err == nil && press != nil && press.panel == b {
			switch {
			case event.Motion:
				_, err = b.motion(press, event.X, event.Y)
			case event.Button == 1 && !event.Pressed:
				_, err = b.finish(press, false)
			case event.Button == 2 && event.Pressed && press.drag != nil:
				_, err = b.finish(press, true)
			}
		}
		t.inputError = errors.Join(t.inputError, err)
	})
	*handles = append(*handles, p.scrollHandle)
}

func (p *comboPopupSkin) refreshScroll(view *scene, painting bool) error {
	if p.scrollOwner == nil {
		return errors.New("Combo overflow has no input owner")
	}
	owner := p.scrollOwner()
	if owner == nil {
		return errors.New("Combo overflow lost its current owner")
	}
	s := scene{w: view.w, tree: owner, nativeGuard: view.nativeGuard}
	if s.integer(p.vertical, "is_visible_in_tree") == 0 {
		p.pendingHeight = 0
		s.w.hidePopupBar(p.client)
		return s.err
	}
	p.mountingBar = true
	defer func() { p.mountingBar = false }()
	rect := s.observedRect(p.vertical)
	if s.err != nil || rect[3] <= 0 {
		return s.err
	}
	total, page := s.real(p.vertical, "get_max"), s.real(p.vertical, "get_page")
	offset := s.integer(p.scroll, "get_v_scroll")
	if s.err != nil {
		return s.err
	}

	if page != float64(rect[3]) {
		s.w.hidePopupBar(p.client)
		if p.pendingHeight == rect[3] && !painting {
			return fmt.Errorf("Combo page %v still disagrees with sorted bar %v", page, rect)
		}
		if painting && p.pendingHeight != rect[3] {
			p.pendingHeight = rect[3]
			s.set(p.scroll, "queue_sort")
		}
		return s.err
	}
	p.pendingHeight = 0
	if total == page {
		s.w.hidePopupBar(p.client)
		return s.err
	}
	if p.client == nil {
		m, err := p.table.TableScrollMetrics()
		if err != nil {
			return err
		}

		if rect[2] != float32(m.Scroll[0]) {
			return nil
		}
		v := &tabSourceScroll{viewport: p.scroll, content: p.content, style: p.table}
		c := &tabScrollClient{owner: v, popup: p, window: s.w, style: p.table, metrics: theme.ScrollPanelMetrics{Table: p.table, Bars: m}}
		c.bars = [2]nodeRef{s.borrowedNode(p.scroll, "get_h_scroll_bar"), p.vertical}
		v.client, p.client = c, c
		if owner == s.w.menuScrollOwner {

			owner.menuScrolls = append(owner.menuScrolls, v)
		}
		c.bindAnchors(&s)
		if s.err != nil {
			return s.err
		}
		if err = c.mountBars(&s); err != nil {
			return err
		}
		c.configured = true
	}
	c := p.client
	if !c.configured {
		return errors.New("incomplete Combo scrollbar")
	}
	if total != float64(int32(total)) || page <= 0 || total < page || rect[2] != float32(c.metrics.Bars.Scroll[0]) {
		return fmt.Errorf("invalid Combo scrollbar allocation %v range %v page %v", rect, total, page)
	}
	b := c.presentation[1]
	if c.presence.Vertical && c.ready && c.client[1] == int32(page) && c.owner.extent[1] == int32(total) && c.offset[1] == int32(offset) {
		return nil
	}
	c.client[1], c.owner.extent[1], c.offset[1] = int32(page), int32(total), int32(offset)
	opening := !c.presence.Vertical
	c.presence.Vertical = true
	live := c.scene()
	if err := b.refresh(&live); err != nil {
		return err
	}
	c.ready, c.validated = true, true
	if opening {
		s.w.popupBars = append(s.w.popupBars, c)
	}
	return live.err
}
