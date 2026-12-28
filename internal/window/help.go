//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "scene.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"slices"
	"unsafe"

	"bonasusx5/internal/gfc"
)

type screenHelp struct {
	local  nodeRef
	owner  uint64
	parent nodeRef
	area   gfc.HelpArea
	panel  *helpNode
	report SceneReport
}

func (h *screenHelp) bindLocal(s *scene, area gfc.HelpArea) error {
	tips := &s.tree.staticTips
	if h.local != nil {
		if h.area == area && tips.targets[h.local] != nil {
			return nil
		}
		delete(tips.targets, h.local)
		h.local = nil
	}
	if !area.Visible || area.Local == ([3]uint64{}) {
		return nil
	}
	for node, in := range s.tree.hoverTargets {
		if in.HelpSource() != area.HelpSource {
			continue
		}
		style, err := area.Style.StandardToolTip()
		if err != nil {
			return err
		}
		metrics, err := style.ControlToolTipMetrics()
		if err != nil {
			return err
		}

		metrics.ShowDelay, metrics.HideDelay = 0, 30000
		metrics.MaxWidth = s.w.engine.Int("ToolTipWidth", 260)
		if tips.targets == nil {
			tips.targets = make(map[nodeRef]*staticTipTarget)
		}
		var content nodeRef
		anchor := node
		if in.IsScreen() {
			content = s.tree.screenLayers[in.Dialog].content
			if in.Cell != nil {
				anchor = s.tree.buttonTargets[node].helpAnchor
				if anchor == nil {
					continue
				}
			}
		} else if !in.IsForm() {

			anchor = nil
		}
		tips.targets[node] = &staticTipTarget{screenContent: content, anchor: anchor, style: style, metrics: metrics, text: "<font=2>" + area.Text + "</font>"}
		h.local = node
		break
	}
	return nil
}

func (h *screenHelp) update(s *scene, area gfc.HelpArea) error {
	if err := h.bindLocal(s, area); err != nil {
		return err
	}
	if !area.Visible || area.Local != ([3]uint64{}) {
		if h.panel != nil && h.area.Visible {
			s.set(h.panel.box, "set_visible", false)
		}
		if s.checkNativeGuard() {
			h.area = area
		}
		return s.err
	}
	if h.panel != nil && h.panel.area == area {
		if !h.area.Visible || h.area.Local != ([3]uint64{}) {
			s.set(h.panel.box, "set_visible", true)
		}
		if s.checkNativeGuard() {
			h.area = area
		}
		return s.err
	}
	var report SceneReport
	wrap := area.Width
	if h != &s.tree.hudMessages {
		wrap = s.w.plotHelpWidth(wrap)
	}
	next := s.drawHelp(h.parent, area, wrap, &report)
	if s.err == nil {
		s.err = next.layout(s, &report)
	}
	if s.err != nil {
		if next != nil && next.box != nil {
			s.err = errors.Join(s.err, s.w.destroySceneNode(next.box))
		}
		return s.err
	}
	if h.panel != nil {
		s.err = errors.Join(s.err, s.w.destroySceneNode(h.panel.box))
	}
	if !s.checkNativeGuard() {
		return s.err
	}
	h.area, h.panel, h.report = area, next, report
	return nil
}

func (t *DialogTree) reportHelp() {
	t.report.Widgets = t.baseWidgets
	t.report.Textures = t.report.Textures[:t.baseTextures:t.baseTextures]
	t.report.Help = nil
	for _, h := range t.help {
		if h.area.Local != ([3]uint64{}) {
			if h.local != nil {
				t.report.Help = append(t.report.Help, h.area.Text)
			}
			continue
		}
		if h.area.Visible && h.panel != nil {
			t.report.Widgets += h.report.Widgets
			t.report.Help = append(t.report.Help, h.area.Text)
			t.report.Textures = append(t.report.Textures, h.report.Textures...)
		}
	}
}

type helpNode struct {
	area               gfc.HelpArea
	parent, box, label nodeRef
	size               vec2
	wrap               int32
}

func (s *scene) drawHelp(parent nodeRef, area gfc.HelpArea, wrap int32, report *SceneReport) *helpNode {
	if !area.Visible {
		return nil
	}

	box := s.add(parent, "Control")
	s.set(box, "set_mouse_filter", 2)
	label := s.add(box, "RichTextLabel")
	node := &helpNode{area: area, parent: parent, box: box, label: label, wrap: wrap}
	text := "<font=2>" + area.Text + "</font>"
	if area.Style.Name != "" {
		face, e := area.Style.NumericFont(2, "")
		if e != nil {
			s.err = e
			return node
		}
		font, e := s.w.titleFont(face)
		if e != nil {
			s.err = e
			return node
		}
		s.styleTitleLabel(label, &font.face)
		s.set(label, "set_autowrap_mode", 3)
		s.setFaceCaption(label, text, 1, area.Style)
	} else {

		s.set(label, "set_mouse_filter", 2)
		s.set(label, "set_use_bbcode", true)
		s.set(label, "set_scroll_active", false)
		s.set(label, "set_fit_content", true)
		s.setCaption(label, text, 1)
	}
	s.set(label, "set_size", vec2{float32(max(1, wrap)), 0})
	report.Help = append(report.Help, area.Text)
	report.Widgets++
	return node
}

func (h *helpNode) layout(s *scene, report *SceneReport) error {
	width := s.integer(h.label, "get_content_width")
	height := s.integer(h.label, "get_content_height")
	if s.err != nil {
		return s.err
	}
	if h.wrap > 0 {
		width = min(width, int(h.wrap))
	}
	const pad = 4
	h.size = vec2{float32(width + 2*pad), float32(height + 2*pad)}
	s.set(h.box, "set_size", h.size)
	s.set(h.label, "set_position", vec2{pad, pad})
	s.set(h.label, "set_size", vec2{float32(width), float32(height)})
	style := h.area.Style
	if style.Name != "" {
		const prefix = "GFC_CtrlTheme_Bitmap_Control_Panel_Skin_Inner_"
		layers, err := style.BitmapLayers(prefix + "Default")
		if err != nil {
			return err
		}
		for _, state := range []string{"Disable", "Winoff", "WinoffDisable"} {
			other, err := style.BitmapLayers(prefix + state)
			if err != nil {
				return err
			}
			if !slices.Equal(other, layers) {
				return fmt.Errorf("%s: help panel requires state %s", style.Name, state)
			}
		}
		plans, why, err := s.planLayers(layers, int(h.size.X), int(h.size.Y), 0)
		if err != nil {
			return err
		}
		if why != "" {
			return fmt.Errorf("%s: %s", style.Name, why)
		}
		background, err := s.paintLayers(h.box, plans, report)
		if err != nil {
			return err
		}
		s.set(h.box, "move_child", background, 0)
	}
	h.place(s)
	return s.err
}

func (h *helpNode) place(s *scene) {
	x, y := float32(h.area.X), float32(h.area.Y)-h.size.Y
	if h.area.Floating {
		var p [2]C.float
		var f C.x5_win_error
		if C.x5_control_mouse(s.w.native, unsafe.Pointer(h.parent), &p[0], &f) == 0 {
			s.err = errors.New(C.GoString(&f.text[0]))
			return
		}
		x = float32(h.area.X) + float32(p[0])
		y = float32(h.area.Y) + float32(p[1])
	}
	s.set(h.box, "set_position", vec2{x, y})
}

func (w *Window) placeHelp() error {
	if w.gui == nil || len(w.gui.help) == 0 {
		return nil
	}
	s := scene{w: w}
	for _, h := range w.gui.help {
		if h.area.Visible && h.area.Floating && h.panel != nil {
			h.panel.place(&s)
		}
		if s.err != nil {
			break
		}
	}
	return s.err
}
