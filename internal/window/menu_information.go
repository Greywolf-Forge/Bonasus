//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT

package window

import (
	"fmt"

	"bonasusx5/internal/gfc"
)

type MenuInformation struct {
	Logo      string
	Rows      [][2]string
	Cancel    string
	Completed <-chan struct{}
	Progress  func() int
}

func (s *scene) menuInformation(root nodeRef, page ChoicePage, listen func(nodeRef, string, func()), done func(int)) (func(), error) {
	menu, info := page.MainStart, page.Information
	if menu == nil || len(info.Rows) == 0 || info.Logo == "" || page.Accept == "" || (info.Cancel != "" && info.Completed != nil) {
		return nil, fmt.Errorf("incomplete menu information dialog")
	}
	skin, err := menu.dialogStyle("Panel_TanT_Style")
	if err != nil {
		return nil, err
	}
	padding, err := menuBoxInsets(skin.body, [4]int{-1, -1, -1, -1})
	if err != nil {
		return nil, err
	}
	header, err := menu.theme.SectionHeading()
	if err != nil {
		return nil, err
	}
	value, err := menu.theme.StandardLabel()
	if err != nil {
		return nil, err
	}
	modal, err := menu.theme.ButtonStyle("Panel_Modal_Style")
	if err != nil {
		return nil, err
	}
	if modal == nil {
		return nil, fmt.Errorf("missing active modal panel style")
	}
	paint, err := modal.Panel("Default")
	if err != nil {
		return nil, err
	}
	s.set(root, "set_anchors_and_offsets_preset", 15)
	back := ChoicePage{Rows: page.Rows, Back: page.Back}
	background := menu.present(s, s.add(root, "Control"), back, nil, listen, nil)
	if s.err != nil {
		return nil, s.err
	}
	shield := s.add(root, "Control")
	s.set(shield, "set_anchors_and_offsets_preset", 15)
	s.set(shield, "set_mouse_filter", 0)
	s.set(shield, "set_z_index", 2)
	shade, err := s.newResizeThemePaint(shield, paint.Layers, gfc.Rect{}, 0)
	if err != nil {
		return nil, err
	}
	s.set(shade.root, "show")
	frame := s.add(shield, "Control")
	content := s.add(frame, "Control")
	logo := s.add(content, "TextureRect")
	s.set(logo, "set_expand_mode", 1)
	s.set(logo, "set_mouse_filter", 2)
	image, err := s.attachTexture(logo, info.Logo)
	if err != nil {
		return nil, err
	}
	logoWidth, logoHeight := int32(image.Width), int32(image.Height)
	var rowHeight int32
	var columns [2]int32
	rows := make([][2]menuHeading, len(info.Rows))
	for i, row := range info.Rows {
		for j, text := range row {
			style := value
			if j == 0 {
				style = header
			}
			h, err := s.menuHeading(content, text, style)
			if err != nil {
				return nil, err
			}
			rows[i][j] = h
			rowHeight = max(rowHeight, h.height)
			columns[j] = max(columns[j], h.width)
		}
	}
	ok, size, err := s.menuDialogButton(content, skin.button, page.Accept)
	if err != nil {
		return nil, err
	}

	const minWidth = 500
	gap, space := menu.theme.HSpacing, menu.theme.VSpacing
	var cancel nodeRef
	var cancelSize [2]int32
	buttonWidth, buttonHeight := size[0], size[1]
	if info.Cancel != "" {
		cancel, cancelSize, err = s.menuDialogButton(content, skin.button, info.Cancel)
		if err != nil {
			return nil, err
		}
		buttonWidth += gap + cancelSize[0]
		buttonHeight = max(buttonHeight, cancelSize[1])
	}
	tableHeight := int32(padding[1]+padding[3]) + int32(len(rows))*(rowHeight+space) - space
	innerWidth := max(logoWidth, buttonWidth, columns[0]+columns[1]+gap+int32(padding[0]+padding[2]))
	width := max(minWidth, innerWidth+2*gap+int32(skin.FrameMargin[0]+skin.FrameMargin[2]))
	height := int32(skin.BarHeight+skin.FrameMargin[1]+skin.FrameMargin[3]) + 6*space + logoHeight + tableHeight + buttonHeight
	client, err := s.menuDialogFrame(frame, skin.TitledWindowPaint, width, height, page.Title)
	if err != nil {
		return nil, err
	}
	table := gfc.Rect{X: client.X + gap, Y: client.Y + 2*space + logoHeight, Width: client.Width - 2*gap, Height: tableHeight}
	if _, err = s.selectorPanel(frame, skin.body, table); err != nil {
		return nil, err
	}
	s.set(frame, "move_child", content, -1)
	s.place(content, gfc.Rect{Width: width, Height: height})
	s.place(logo, gfc.Rect{X: (width - logoWidth) / 2, Y: client.Y + space, Width: logoWidth, Height: logoHeight})
	leftEdge := table.X + int32(padding[0]) + columns[0]
	rightEdge := table.X + table.Width - int32(padding[2]) - columns[1] - gap
	x := max(leftEdge, min((width-gap)/2, rightEdge))
	y := table.Y + int32(padding[1])
	for _, row := range rows {
		for j, h := range row {
			left := x - h.width
			if j == 1 {
				left = x + gap
			}
			s.place(h.clip, gfc.Rect{X: left, Y: y + (rowHeight-h.height)/2, Width: h.width, Height: h.height})
		}
		y += rowHeight + space
	}
	left, bottom := (width-buttonWidth)/2, client.Y+client.Height-space
	s.place(ok, gfc.Rect{X: left, Y: bottom - size[1], Width: size[0], Height: size[1]})
	closed := false
	finish := func(index int) {
		if !closed && s.err == nil {
			closed = true
			done(index)
		}
	}
	dismiss := func() { finish(-1) }
	s.modalCancel(shield, false, dismiss)
	if info.Completed != nil {
		listen(ok, "pressed", dismiss)
	} else {
		listen(ok, "pressed", func() { finish(0) })
	}
	order := []nodeRef{ok}
	if info.Cancel != "" {
		s.place(cancel, gfc.Rect{X: left + size[0] + gap, Y: bottom - cancelSize[1], Width: cancelSize[0], Height: cancelSize[1]})
		listen(cancel, "pressed", dismiss)
		order = append(order, cancel)
	}
	s.menuFocusOrder(order)
	s.set(order[len(order)-1], "grab_focus")
	barHeight := int32(skin.BarHeight)
	bar := s.add(frame, "Control")
	s.set(bar, "set_mouse_filter", 0)
	s.place(bar, gfc.Rect{Width: width, Height: barHeight})
	var drag *windowDrag
	var area, bounds gfc.Rect
	if err := s.dialogPointer(bar, func(e GroundEvent) {
		if !e.Motion && e.Button == 1 {
			drag = nil
			if e.Pressed {
				drag = &windowDrag{x: e.X, y: e.Y, start: bounds}
			}
		} else if e.Motion && drag != nil {
			if e.HeldButtons&1 == 0 {
				drag = nil
				return
			}
			dx := int32(e.X-drag.x) + bounds.X - drag.start.X
			dy := int32(e.Y-drag.y) + bounds.Y - drag.start.Y
			bounds = drag.drag(dx, dy, barHeight, area)
			s.place(frame, bounds)
		}
	}); err != nil {
		return nil, err
	}
	dirty := true
	lastPercent := -1
	listen(shield, "resized", func() { dirty = true })
	return func() {
		background()
		if s.err == nil && info.Progress != nil {
			percent := min(100, max(0, info.Progress()))
			if percent != lastPercent {
				lastPercent = percent
				s.setFaceCaption(rows[len(rows)-1][1].label, fmt.Sprintf("%d%%", percent), 1, value.Label)
			}
		}
		if dirty && s.err == nil {
			dirty, drag = false, nil
			area = windowRect(s.observedRect(shield))
			bounds = gfc.Rect{X: (area.Width - width) / 2, Y: (area.Height - height) / 2, Width: width, Height: height}
			if err := shade.update(s, gfc.Rect{Width: area.Width, Height: area.Height}); err != nil {
				s.err = err
				return
			}
			s.place(frame, bounds)
			if page.Mapped != nil {
				r := MainStartBounds{Panel: s.observedRect(frame), Accept: s.observedRect(ok)}
				if info.Cancel != "" {
					r.Back = s.observedRect(cancel)
				}
				page.Mapped(r)
			}
		}
		if s.err == nil {
			s.err = s.tree.refreshButtonVisuals(s)
		}
		select {
		case <-info.Completed:
			finish(0)
		default:
		}
	}, s.err
}
