//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "texture.h"
#include "scene.h"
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

type multiListView struct {
	node     nodeRef
	report   MultiListReport
	textures []SceneTexture
}

func (s *scene) drawMultiList(parent nodeRef, owner uint64, widget int, v gfc.ScreenWidget, signal cgo.Handle) nodeRef {

	report := &SceneReport{}
	frame := s.tree.frame
	if s.paintFrame != nil {
		frame = s.paintFrame
	}
	scroll := s.add(parent, "ScrollContainer")
	s.set(scroll, "set_force_pass_scroll_events", false)
	s.set(scroll, "set_horizontal_scroll_mode", 3)
	s.set(scroll, "set_vertical_scroll_mode", 3)
	surface := s.add(scroll, "Control")
	s.set(surface, "set_mouse_filter", 1)
	receiver := gfc.Input{Frame: frame, Dialog: owner, Control: widget}
	if !receiver.ScreenHitTestable() {
		s.set(scroll, "set_mouse_filter", 2)
		s.set(surface, "set_mouse_filter", 2)
	}
	width := v.Rect.Width
	cells, height, offset, err := v.Multi.Layout(width)
	if err != nil {
		s.err = err
		return scroll
	}
	pitch := int64(v.Multi.ItemHeight) + 2

	var rows *textListScroll
	if v.Rect.Height > 0 && height > v.Rect.Height && int64(height) > pitch {
		rows = &textListScroll{gridPitch: int32(pitch)}
		s.set(scroll, "set_vertical_scroll_mode", 1)
		if s.err = s.mountRowScroll(scroll, surface, v.NamedStyle, rows); s.err != nil {
			return scroll
		}
		width = max(0, width-rows.client.metrics.Bars.Scroll[0])
		if v.Multi.Columns(width) != v.Multi.Columns(v.Rect.Width) {
			cells, height, offset, err = v.Multi.Layout(width)
			if err != nil {
				s.err = err
				return scroll
			}
		}
		rows.gridRows = height / rows.gridPitch
		if !receiver.ScreenHitTestable() {
			s.set(surface, "set_mouse_filter", 2)
			s.set(rows.client.presentation[1].hit, "set_mouse_filter", 2)
		}
	}
	scrollHeight, err := gfc.UniformTableScrollExtent(int64(height)/pitch, pitch, int64(max(0, v.Rect.Height)))
	if err != nil {
		s.err = fmt.Errorf("multi-list %s: %w", v.Name, err)
		return scroll
	}
	columns := v.Multi.Columns(width)
	minWidth := columns * (v.Multi.ItemWidth + 2)
	if rows != nil {
		rows.padding = scrollHeight
		minWidth = 0
		s.set(surface, "set_h_size_flags", 3)
	}
	s.set(surface, "set_custom_minimum_size", vec2{float32(minWidth), float32(scrollHeight)})
	var fill, border []themeDraw
	if len(cells) > 0 {
		fill, border = s.multiCellLayers(v.NamedStyle, v.Multi.ItemWidth, v.Multi.ItemHeight)
		if s.err != nil {
			return scroll
		}
	}
	physical := s.tree.physicalSlot(owner, widget)

	var signals map[gfc.CellAddress]int
	if s.paintFrame != nil && signal != 0 && len(cells) != 0 {
		signals = make(map[gfc.CellAddress]int, len(cells))
		for i, entry := range signal.Value().(*signalTarget).cells {
			if entry.widget == physical {
				signals[entry.address] = -1 - i
			}
		}
	}
	for _, cell := range cells {
		button := s.add(surface, "Button")
		s.set(button, "set_flat", true)

		input := gfc.Input{Frame: frame, Dialog: owner, Control: widget, Cell: &cell.Address}
		s.set(button, "set_disabled", !input.SameButton(input))
		if !input.ScreenHitTestable() {
			s.set(button, "set_mouse_filter", 2)
		}
		s.place(button, cell.Bounds)
		s.paintMultiCell(button, cell.Item.Art, cell.Rect.Width, cell.Rect.Height, fill, border, report)
		if s.err != nil {
			return scroll
		}
		if cell.Item.Disabled {
			if err := s.bindDisabledCell(button, owner, v, cell, report); err != nil {
				s.err = err
				return scroll
			}
		}
		if err := s.bindPulseCell(button, owner, v, cell, report); err != nil {
			s.err = err
			return scroll
		}
		if signal != 0 {
			target := signal.Value().(*signalTarget)
			index := signals[cell.Address]
			if index == 0 {
				target.cells = append(target.cells, screenCellTarget{physical, cell.Address})
				index = -len(target.cells)
			}
			s.listenCell(button, scroll, owner, index, signal)
			if s.err == nil {
				hit := s.tree.buttonTargets[button]
				hit.multiCell = true
				s.tree.buttonTargets[button] = hit
			}
		}
	}
	key := controlKey{owner, v.Allocation()}

	if p, ok := s.tree.scrollPositions[key]; ok && p.request != v.Multi.ScrollRequest && !v.Multi.ResetScroll {
		p.request, p.y = v.Multi.ScrollRequest, int(offset)
		s.tree.scrollPositions[key] = p
	}
	lastWidth := s.tree.scrollPositions[key].multiWidth
	s.trackScroll(scroll, owner, v, v.Multi.ScrollRequest, offset)
	position := s.tree.scrollPositions[key]
	position.multiWidth = lastWidth

	if !v.Hidden {
		position.multiWidth = width
	}
	s.tree.scrollPositions[key] = position
	s.tree.multiLists = append(s.tree.multiLists, multiListView{node: scroll, textures: report.Textures, report: MultiListReport{Widget: v.Name, Owner: owner, Allocation: v.Allocation(), Columns: columns, Lists: v.Multi.CurrentLists(), Cells: cells}})
	return scroll
}

func (s *scene) multiCellLayers(style theme.Style, width, height int32) (fill, border []themeDraw) {

	if style.Name != "" {
		inner, overlay, e := style.MultiListIdleLayers(width, width+2)
		if e != nil {
			s.err = e
			return
		}
		plan := func(layers []theme.PanelLayer) []themeDraw {
			p, why, e := s.planLayers(layers, int(width)+2, int(height)+2, 0)
			if e != nil {
				s.err = e
			} else if why != "" {
				s.err = fmt.Errorf("multi-list item skin: %s", why)
			}
			return p
		}
		fill, border = plan(inner), plan(overlay)
		if s.err != nil {
			return
		}
	}

	return
}
func (s *scene) paintMultiCell(button nodeRef, art string, width, height int32, fill, border []themeDraw, report *SceneReport) {
	var failure C.x5_win_error
	if C.x5_blank_button(s.w.native, unsafe.Pointer(button), &failure) == 0 {
		s.err = errors.New(C.GoString(&failure.text[0]))
		return
	}
	if _, e := s.paintLayers(button, fill, report); e != nil {
		s.err = e
		return
	}
	if art != "" {
		image := s.add(button, "TextureRect")
		s.set(image, "set_mouse_filter", 2)
		s.set(image, "set_expand_mode", 1)
		s.set(image, "set_stretch_mode", 0)
		s.place(image, gfc.Rect{X: 1, Y: 1, Width: width, Height: height})
		texture, e := s.attachButtonArt(image, art)
		if e != nil {
			s.err = e
			return
		}
		report.Textures = append(report.Textures, texture)
	}

	if _, e := s.paintLayers(button, border, report); e != nil {
		s.err = e
		return
	}

}
