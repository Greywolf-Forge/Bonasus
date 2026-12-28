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
	"math"
	"runtime/cgo"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

func (s *scene) drawTextList(parent nodeRef, screen gfc.Screen, widget int, v gfc.ScreenWidget, report *SceneReport, signal cgo.Handle) nodeRef {
	root := s.add(parent, "Control")
	list := v.List
	ref := gfc.ActivityRef{Screen: screen.Handle(), Allocation: v.Allocation()}
	scroll, selected := s.mountTextList(root, v, report, s.screenTableOwner(), ref, func(button nodeRef, i int) {
		address := gfc.CellAddress{Row: 0, Ordinal: int32(i)}
		input := gfc.Input{Frame: s.tree.frame, Dialog: screen.Handle(), Control: widget, Cell: &address}
		s.set(button, "set_disabled", !input.SameButton(input))
		if !input.ScreenHitTestable() {
			s.set(button, "set_mouse_filter", 2)
		}
		if signal != 0 {
			target := signal.Value().(*signalTarget)
			target.cells = append(target.cells, screenCellTarget{widget, address})
			s.listenCell(button, root, screen.Handle(), -len(target.cells), signal)
		}
	})
	if s.err != nil {
		return root
	}
	key := controlKey{screen.Handle(), v.Allocation()}
	old := s.tree.scrollPositions[key]

	s.trackScroll(scroll, screen.Handle(), v, old.request, 0)
	if selected != nil && list.Ensure != 0 && old.request != list.Ensure {
		s.tree.textListEnsures = append(s.tree.textListEnsures, textListEnsure{key, scroll, selected, list.Ensure})
		if s.err == nil {
			s.err = s.w.listenBeforeDraw()
		}
	}
	return root
}

func (s *scene) mountTextList(root nodeRef, v gfc.ScreenWidget, report *SceneReport, owner tableOwner, ref gfc.ActivityRef, bind func(nodeRef, int)) (scroll, selected nodeRef) {
	s.set(root, "set_clip_contents", true)
	m, err := v.NamedStyle.TableMetrics()
	if err != nil {
		s.err = err
		return
	}
	scroll = s.add(root, "ScrollContainer")
	s.set(scroll, "set_horizontal_scroll_mode", 0)
	s.set(scroll, "set_force_pass_scroll_events", false)
	s.set(scroll, "set_anchors_and_offsets_preset", 15)
	for side, margin := range m.Border {
		if side >= 2 {
			margin = -margin
		}
		s.set(scroll, "set_offset", side, float64(margin))
	}
	stack := s.add(scroll, "VBoxContainer")
	s.set(stack, "add_theme_constant_override", "separation", 0)
	s.set(stack, "set_h_size_flags", 3)

	list := v.List
	inks := tableInks{}
	fontForState := s.tableCellFonts(v, report)
	var rowNodes []nodeRef
	for i, item := range list.Rows[:list.Visible] {
		if item.Text == "" {
			continue
		}
		row := s.add(stack, "MarginContainer")
		rowNodes = append(rowNodes, row)
		s.set(row, "set_clip_contents", true)
		background, err := s.drawTableRowBackground(row, v.NamedStyle, v.Name, i, textListSelected(v, i), v.Disabled, report)
		if err != nil {
			s.err = err
			return
		}

		button := s.add(row, "Button")
		var failure C.x5_win_error
		if C.x5_blank_button(s.w.native, unsafe.Pointer(button), &failure) == 0 {
			s.err = errors.New(C.GoString(&failure.text[0]))
			return
		}
		s.set(button, "set_action_mode", 0)
		background.ref = ref
		background.bindHover(s, button, scroll)
		bind(button, i)
		bounds := s.add(row, "MarginContainer")
		s.set(bounds, "set_mouse_filter", 2)
		for k, edge := range []string{"left", "top", "right", "bottom"} {
			s.set(bounds, "add_theme_constant_override", "margin_"+edge, m.Content[k]+m.Text[k])
		}
		role := theme.TableTextDefault
		if textListSelected(v, i) {
			role = theme.TableTextSelect
		}
		font, err := fontForState(role != theme.TableTextDefault)
		if err != nil {
			s.err = fmt.Errorf("list %s row %d font: %w", v.Name, i, err)
			return
		}
		label := s.tableLabel(bounds, font)
		group := inks.get(s, v, background.ref, role)
		s.set(label, "set_fit_content", true)
		s.set(label, "set_autowrap_mode", 3)
		align := item.Justify
		if align&1 != 0 {
			align = 1
		} else if align&2 != 0 {
			align = 2
		}
		plain := group.bind(s, label, item.Text, align)
		s.set(button, "set_accessibility_name", plain)
		if int32(i) == list.Selected {
			selected = row
		}
	}
	if err := s.drawOwnedTableInnerBackground(root, scroll, stack, v.NamedStyle, v.Name, v.Disabled, report, owner, ref); err != nil {
		s.err = err
		return
	}
	if err := s.mountTextListScroll(scroll, stack, rowNodes, v.NamedStyle); err != nil {
		s.err = err
		return
	}
	s.trackTextListCursor(scroll, scroll, &s.tree.textListScrolls[len(s.tree.textListScrolls)-1].tree)
	return scroll, selected
}

func (s *scene) mountTabList(root nodeRef, key gfc.PaintTarget, n gfc.Node, signal cgo.Handle) {
	list := gfc.TextList{Rows: make([]gfc.TextRow, len(n.Items)), Visible: len(n.Items), Selected: -1}
	for i, text := range n.Items {
		list.Rows[i] = gfc.TextRow{Text: text, Justify: 1}
	}
	mount := s.tree.tabMount
	owner := s.screenTableOwner()
	owner.retain = mount
	owner.current = func() bool { return mount.tree.current() && mount.tree.inputError == nil }
	owner.fail = func(e error) {
		if e != nil && mount.tree.inputError == nil {
			mount.tree.inputError = e
		}
	}

	v := gfc.ScreenWidget{Name: n.Name, NamedStyle: n.NamedStyle, Disabled: n.Disabled, List: &list}
	s.mountTextList(root, v, &s.tree.report, owner, gfc.ActivityRef{}, func(button nodeRef, i int) {
		s.set(button, "set_disabled", n.Disabled)
		if signal == 0 || n.Disabled || n.Action == (gfc.Callback{}) {
			return
		}
		target := signal.Value().(*signalTarget)
		s.notice(button, "button_down", func() {
			if target.alive() {
				target.inbox.Post(gfc.Input{Frame: target.frame, Dialog: key.Owner, Control: key.Index, Value: int32(i)})
			}
		})
	})
}

func (s *scene) textListPreferred(v gfc.ScreenWidget, width int32) (size [2]int, err error) {
	m, err := v.NamedStyle.TableMetrics()
	if err != nil {
		return size, err
	}
	mx := m.Content[0] + m.Content[2] + m.Text[0] + m.Text[2]
	my := m.Content[1] + m.Content[3] + m.Text[1] + m.Text[3]
	fontForState := s.tableCellFonts(v, nil)
	for i, row := range v.List.Rows[:v.List.Visible] {
		if row.Text == "" {
			continue
		}
		font, e := fontForState(textListSelected(v, i))
		if e != nil {
			return size, e
		}
		w, h, e := s.measureListCaption(v, row.Text, font, max(0, int(width)-mx-m.Border[0]-m.Border[2]))
		if e != nil {
			return size, e
		}
		size[0] = max(size[0], w+mx)
		size[1] += h + my
		if size[1] > math.MaxInt32 {
			return size, fmt.Errorf("list rows exceed GFC coordinates")
		}
	}
	size[0] += m.Border[0] + m.Border[2]
	size[1] += m.Border[1] + m.Border[3]
	return size, nil
}

func textListSelected(v gfc.ScreenWidget, i int) bool {
	return !v.SelectionDisabled && v.List.Active && int32(i) == v.List.Selected
}

func (s *scene) measureListCaption(v gfc.ScreenWidget, text string, font *titleFont, width int) (x, y int, err error) {
	if font == nil {
		return s.w.measureTextExtent(text, width)
	}
	if !s.checkNativeGuard() {
		return 0, 0, s.err
	}
	err = s.withFontProbe(font, false, func(p fontProbe) (failure error) {
		size := s.vector2(p.node(s), "get_size")
		if s.err != nil {
			return s.err
		}
		defer func() {
			reset := scene{w: s.w}

			p.set(&reset, "set_text", "")
			p.set(&reset, "set_size", size)
			failure = errors.Join(failure, reset.err)
		}()
		p.set(s, "set_text", "")
		p.set(s, "set_autowrap_mode", 3)
		p.set(s, "set_size", vec2{float32(width), 0})
		n := p.node(s)
		if s.err != nil {
			return s.err
		}
		s.setFaceCaption(n, text, 1, v.NamedStyle)
		x = s.integer(p.node(s), "get_content_width")
		y = s.integer(p.node(s), "get_content_height")
		if s.err != nil {
			return s.err
		}
		if x < 0 || y < 0 || x > math.MaxInt32 || y > math.MaxInt32 {
			return errors.New("list caption outside GFC coordinates")
		}
		return nil
	})
	if err != nil {
		return 0, 0, err
	}
	return x, y, nil
}
