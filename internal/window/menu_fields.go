//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"fmt"
	"math"
	"strings"
)

type MenuField struct {
	Title, Text string
	Options     []string
	Selected    int
}

func (s *scene) menuFields(root nodeRef, page ChoicePage, listen func(nodeRef, string, func()), edited func(nodeRef, func(string)), done func(int)) (func(), error) {
	menu := page.MenuFooter
	if menu == nil || len(page.Fields) == 0 {
		return nil, fmt.Errorf("pregame fields require a menu and values")
	}
	style, err := menu.theme.MapSelectorPanel()
	if err != nil {
		return nil, err
	}
	if style == nil {
		return nil, fmt.Errorf("pregame form requires Panel_Main_Style")
	}
	headingStyle, err := menu.theme.Heading()
	if err != nil {
		return nil, err
	}
	labelStyle, err := menu.theme.SectionHeading()
	if err != nil {
		return nil, err
	}
	s.set(root, "set_anchors_and_offsets_preset", 15)
	frame := s.w.setupPanel(0, 0)

	frame.Width = frame.Width * 56 / 100
	panel, err := s.selectorPanel(root, *style, gfc.Rect{Width: frame.Width, Height: frame.Height})
	if err != nil {
		return nil, err
	}
	area, err := selectorBoxClient(*style, frame.Width, frame.Height)
	if err != nil {
		return nil, err
	}
	title, err := s.menuHeading(panel, strings.ToUpper(page.Title), headingStyle)
	if err != nil {
		return nil, err
	}
	height := int32(title.place(s, area)) + menu.theme.VSpacing
	area.Y += height
	area.Height -= height
	black, err := menu.theme.ButtonStyle("Panel_Black25_Style")
	if err != nil {
		return nil, err
	}
	tan, err := menu.theme.ButtonStyle("Panel_TanT_Style")
	if err != nil {
		return nil, err
	}
	if black == nil || tan == nil {
		return nil, fmt.Errorf("player details requires Black25 and TanT")
	}
	content, err := s.selectorPanel(panel, *black, area)
	if err != nil {
		return nil, err
	}
	area, err = selectorBoxClient(*black, area.Width, area.Height)
	if err != nil {
		return nil, err
	}
	portrait := gfc.Rect{Width: 146, Height: 162, X: area.X + (area.Width-146)/2, Y: area.Y}
	surface, err := s.menuPreviewSurface(content, menu.theme, portrait, false)
	if err != nil {
		return nil, err
	}
	if err = surface.show(s, page.PlayerPortrait, page.PlayerIcon, page.PlayerBackdrop); err != nil {
		return nil, err
	}
	leaderStyle, err := menu.theme.LeaderHeading()
	if err != nil {
		return nil, err
	}
	header, err := s.menuHeading(content, strings.ToUpper(page.PlayerHeading), leaderStyle)
	if err != nil {
		return nil, err
	}
	dy := portrait.Height + menu.theme.VSpacing
	area.Y += dy
	area.Height -= dy
	dy = int32(header.place(s, area)) + menu.theme.VSpacing
	area.Y += dy
	area.Height -= dy
	form, err := s.selectorPanel(content, *tan, area)
	if err != nil {
		return nil, err
	}
	area, err = selectorBoxClient(*tan, area.Width, area.Height)
	if err != nil {
		return nil, err
	}
	edits := make([]nodeRef, len(page.Fields))
	var editSkins []*editVisual
	labels := make([]menuHeading, len(edits))
	var labelWidth, totalHeight int32
	heights := make([]int32, len(edits))
	for i, f := range page.Fields {
		if f.Options != nil {
			return nil, fmt.Errorf("text form received catalog field %q", f.Title)
		}
		labels[i], err = s.menuHeading(form, f.Title, labelStyle)
		if err != nil {
			return nil, err
		}
		labelWidth = max(labelWidth, labels[i].width)
		n, skin, e := s.menuFieldEdit(form, menu, f.Text, listen, edited)
		if e != nil {
			return nil, e
		}
		edits[i] = n
		editSkins = append(editSkins, skin)
		heights[i] = max(labels[i].height, int32(s.vector2(n, "get_combined_minimum_size").Y))
		totalHeight += heights[i]
	}
	totalHeight += int32(len(edits)-1) * menu.theme.VSpacing
	rowY := area.Y + max(0, (area.Height-totalHeight)/2)
	for i, n := range edits {
		label := labels[i]
		label.place(s, gfc.Rect{X: area.X + labelWidth - label.width, Y: rowY + (heights[i]-label.height)/2, Width: label.width, Height: label.height})
		x := labelWidth + menu.theme.HSpacing
		s.place(n, gfc.Rect{X: area.X + x, Y: rowY, Width: area.Width - x, Height: heights[i]})
		rowY += heights[i] + menu.theme.VSpacing
	}
	footer := menu.present(s, root, ChoicePage{Back: page.Back, Mapped: page.Mapped}, &menuConfirmation{page.Accept, true}, listen, func(i int) {
		if i >= 0 {
			for j := range page.Fields {
				page.Fields[j].Text = s.text(edits[j])
			}
		}
		done(i)
	})
	s.set(edits[0], "grab_focus")
	win := s.borrowedNode(root, "get_window")
	dirty := true
	listen(root, "resized", func() { dirty = true })
	return func() {
		if dirty {
			size := s.observedRect(root)
			frame.X, frame.Y = (int32(size[2])-frame.Width)/2, (int32(size[3])-frame.Height)/2
			s.place(panel, frame)
			dirty = false
		}
		footer()
		for _, v := range editSkins {
			if s.err == nil {
				s.err = v.refresh(s, s.integer(win, "has_focus") != 0)
			}
		}
	}, s.err
}

func (s *scene) menuFieldEdit(parent nodeRef, menu *MainStart, value string, listen func(nodeRef, string, func()), edited func(nodeRef, func(string))) (nodeRef, *editVisual, error) {
	n := s.add(parent, "LineEdit")
	editStyle, face, err := menu.theme.Panel.StandardEdit()
	if err != nil {
		return nil, nil, err
	}
	skin, err := s.standardEditVisual(n, editStyle, face)
	if err != nil {
		return nil, nil, err
	}

	listen(n, "resized", func() { skin.surface.dirty = true })
	edit := tabEdit{node: n}
	edit.presentDocument(s, value, nil, 1)
	data, characters, _, err := editStyle.EditLimits()
	if err != nil {
		return nil, nil, err
	}
	limit := gfc.ScreenEdit{StyleMaximum: characters, DataSize: data}
	edited(n, func(input string) {
		if gfc.EditUnits(input) > limit.InputLimit() {
			value, caret := gfc.FitEdit(edit.shown, input, s.integer(n, "get_caret_column"), limit.InputLimit())
			s.set(n, "set_text", value)
			s.set(n, "set_caret_column", caret)
			input = value
		}
		edit.shown = input
	})
	return n, skin, s.err
}

func (s *scene) menuEditPreferred(menu *MainStart, chars int32) ([2]int32, error) {
	style, face, err := menu.theme.Panel.StandardEdit()
	if err != nil {
		return [2]int32{}, err
	}
	g, err := style.EditGeometry()
	if err != nil {
		return [2]int32{}, err
	}
	font, err := s.w.titleFont(face)
	if err != nil {
		return [2]int32{}, err
	}
	ink, err := s.w.staticEditInkX(font)
	if err != nil {
		return [2]int32{}, err
	}

	if chars <= 0 {
		return [2]int32{}, fmt.Errorf("menu edit requires an explicit positive character count")
	}
	g.Default[0] = 0
	w, h := g.Preferred(int64(chars)*int64(ink), int64(font.metrics.Height()))
	if w <= 0 || h <= 0 || w > math.MaxInt32 || h > math.MaxInt32 {
		return [2]int32{}, fmt.Errorf("invalid menu edit size %dx%d", w, h)
	}
	return [2]int32{int32(w), int32(h)}, nil
}
