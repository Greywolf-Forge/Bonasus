//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"
	"math"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type menuDialogStyle struct {
	theme.TitledWindowPaint
	body, button theme.Style
}

func (menu *MainStart) dialogStyle(panel string) (d menuDialogStyle, err error) {
	window, err := menu.theme.ButtonStyle("GFC_Control_StandardWindow_Style")
	if err != nil {
		return d, err
	}
	body, err := menu.theme.ButtonStyle(panel)
	if err != nil {
		return d, err
	}
	button, err := menu.theme.ButtonStyle("GFC_Control_StandardButton_Style")
	if err != nil {
		return d, err
	}
	if window == nil || body == nil || button == nil {
		return d, fmt.Errorf("missing active modal form styles for %s", panel)
	}
	d.body, d.button = *body, *button
	d.TitledWindowPaint, err = window.TitledWindowPaint(false)
	return d, err
}

func (s *scene) menuDialogButton(parent nodeRef, button theme.Style, caption string) (nodeRef, [2]int32, error) {
	face, size, err := button.FormButtonSize()
	if err != nil {
		return nil, size, err
	}
	n := s.add(parent, "Button")
	s.set(n, "set_text", caption)
	if err := s.fileFont(n, face); err != nil {
		return nil, size, err
	}
	if err := s.flowButton(n, n, button, caption, nil); err != nil {
		return nil, size, err
	}
	m := s.vector2(n, "get_combined_minimum_size")
	size[0] = max(size[0], int32(math.Ceil(float64(m.X))))
	size[1] = max(size[1], int32(math.Ceil(float64(m.Y))))
	return n, size, s.err
}

func (s *scene) menuDialogFrame(frame nodeRef, skin theme.TitledWindowPaint, width, height int32, caption string) (gfc.Rect, error) {
	client, title, err := gfc.TitledWindowDocks(gfc.Rect{Width: width, Height: height}, skin)
	if err == nil {
		err = s.paintTitledWindow(frame, skin, width, height, client)
	}
	if err == nil {
		err = s.paintWindowTitle(frame, title, caption, skin.Label)
	}
	return client, err
}

func (s *scene) modalFields(root nodeRef, page ChoicePage, listen func(nodeRef, string, func()), edited func(nodeRef, func(string)), done func(int)) (func(), error) {
	menu := page.MenuFooter
	if menu == nil || len(page.Fields) == 0 {
		return nil, fmt.Errorf("modal form requires a menu and fields")
	}
	skin, err := menu.dialogStyle("Panel_Icon1_Style")
	if err != nil {
		return nil, err
	}
	labelStyle, err := menu.theme.StandardLabel()
	if err != nil {
		return nil, err
	}
	headingStyle, err := menu.theme.Heading()
	if err != nil {
		return nil, err
	}

	size, err := s.menuEditPreferred(menu, 15)
	if err != nil {
		return nil, err
	}
	ew, eh := size[0], size[1]
	s.set(root, "set_anchors_and_offsets_preset", 15)
	s.set(root, "set_mouse_filter", 0)
	frame := s.add(root, "Control")
	content := s.add(frame, "Control")
	heading, err := s.menuHeading(content, page.Title, headingStyle)
	if err != nil {
		return nil, err
	}
	var labels []menuHeading
	var edits []nodeRef
	var visuals []*editVisual
	var labelWidth int32
	rowHeight := int32(eh)
	for _, f := range page.Fields {
		if f.Options != nil {
			return nil, fmt.Errorf("modal editor requires text fields")
		}
		h, err := s.menuHeading(content, f.Title, labelStyle)
		if err != nil {
			return nil, err
		}
		n, v, err := s.menuFieldEdit(content, menu, f.Text, listen, edited)
		if err != nil {
			return nil, err
		}
		s.set(n, "set_accessibility_name", f.Title)
		labels = append(labels, h)
		edits = append(edits, n)
		visuals = append(visuals, v)
		labelWidth = max(labelWidth, h.width)
		rowHeight = max(rowHeight, h.height)
	}
	gap, space := menu.theme.HSpacing, menu.theme.VSpacing
	var buttons [2]nodeRef
	var sizes [2][2]int32
	for i, caption := range []string{page.Accept, page.Back} {
		buttons[i], sizes[i], err = s.menuDialogButton(content, skin.button, caption)
		if err != nil {
			return nil, err
		}
		listen(buttons[i], "pressed", func() {
			if i == 0 {
				for j, n := range edits {
					page.Fields[j].Text = s.text(n)
				}
				done(0)
			} else {
				done(-1)
			}
		})
	}
	s.modalCancel(root, false, func() { done(-1) })

	padding, err := menuBoxInsets(skin.body, [4]int{-1, -1, -1, -1})
	if err != nil {
		return nil, err
	}
	innerW := max(labelWidth+gap+int32(ew), sizes[0][0]+gap+sizes[1][0], heading.width)
	innerH := heading.height + space + int32(len(labels))*(rowHeight+space) + max(sizes[0][1], sizes[1][1])
	width := innerW + int32(padding[0]+padding[2]) + int32(skin.FrameMargin[0]+skin.FrameMargin[2])
	height := innerH + int32(padding[1]+padding[3]) + int32(skin.BarHeight+skin.FrameMargin[1]+skin.FrameMargin[3])
	client, err := s.menuDialogFrame(frame, skin.TitledWindowPaint, width, height, page.Title)
	if err != nil {
		return nil, err
	}
	if _, err = s.selectorPanel(frame, skin.body, client); err != nil {
		return nil, err
	}
	s.set(frame, "move_child", content, -1)
	s.place(content, gfc.Rect{X: client.X + int32(padding[0]), Y: client.Y + int32(padding[1]), Width: innerW, Height: innerH})
	heading.place(s, gfc.Rect{Width: innerW, Height: heading.height})
	y := heading.height + space
	for i, h := range labels {
		s.place(h.clip, gfc.Rect{X: labelWidth - h.width, Y: y + (rowHeight-h.height)/2, Width: h.width, Height: h.height})
		s.place(edits[i], gfc.Rect{X: labelWidth + gap, Y: y, Width: innerW - labelWidth - gap, Height: rowHeight})
		y += rowHeight + space
	}
	x := (innerW - sizes[0][0] - gap - sizes[1][0]) / 2
	for i, n := range buttons {
		s.place(n, gfc.Rect{X: x, Y: y, Width: sizes[i][0], Height: sizes[i][1]})
		x += sizes[i][0] + gap
	}
	s.menuFocusOrder(append(edits, buttons[:]...))
	s.set(edits[0], "grab_focus")
	win := s.borrowedNode(frame, "get_window")
	dirty := true
	listen(root, "resized", func() { dirty = true })
	return func() {
		if dirty {
			dirty = false
			r := s.observedRect(root)
			s.place(frame, gfc.Rect{X: (int32(r[2]) - width) / 2, Y: (int32(r[3]) - height) / 2, Width: width, Height: height})
			if page.Mapped != nil {
				page.Mapped(MainStartBounds{Panel: s.observedRect(frame), Back: s.observedRect(buttons[1]), Accept: s.observedRect(buttons[0])})
			}
		}
		active := s.integer(win, "has_focus") != 0
		for _, v := range visuals {
			if s.err == nil {
				s.err = v.refresh(s, active)
			}
		}
		if s.err == nil {
			s.err = s.tree.refreshButtonVisuals(s)
		}
	}, s.err
}
