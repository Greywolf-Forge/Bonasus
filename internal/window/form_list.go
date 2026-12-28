//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "texture.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"unsafe"

	"bonasusx5/internal/gfc"
)

func (s *scene) formListHeight(part gfc.PopupElement, width int) (int, error) {
	metrics, err := part.Choice.Style.TableMetrics()
	if err != nil {
		return 0, err
	}
	innerWidth := max(0, width-metrics.Border[0]-metrics.Border[2]-metrics.Content[0]-metrics.Content[2]-metrics.Text[0]-metrics.Text[2])
	height := int64(metrics.Border[1] + metrics.Border[3])
	for i := int32(0); i < part.Choice.Count; i++ {
		_, h, err := s.w.measureTextExtent(part.Choice.Rows[i].Text, innerWidth)
		if err != nil {
			return 0, err
		}
		height += int64(h + metrics.Content[1] + metrics.Content[3] + metrics.Text[1] + metrics.Text[3])
		if height > math.MaxInt32 {
			return 0, fmt.Errorf("popup ListBox %d exceeds GFC coordinates", part.Group)
		}
	}
	return int(height), nil
}

func (s *scene) drawFormList(parent nodeRef, t, old *DialogTree, q gfc.PopupForm, slot int, p gfc.PopupElement, height int) {
	group, value := s.beginChoiceGroup(t, old, q, slot, p)
	style := p.Choice.Style
	m, err := style.TableMetrics()
	if err != nil {
		s.err = err
		return
	}
	root := s.add(parent, "Control")
	s.set(root, "set_custom_minimum_size", vec2{0, float32(height)})
	s.set(root, "set_h_size_flags", 3)
	s.set(root, "set_clip_contents", true)
	scroll := s.add(root, "ScrollContainer")
	s.set(scroll, "set_anchors_and_offsets_preset", 15)
	s.set(scroll, "set_horizontal_scroll_mode", 0)
	for side, margin := range m.Border {
		if side >= 2 {
			margin = -margin
		}
		s.set(scroll, "set_offset", side, float64(margin))
	}
	stack := s.add(scroll, "VBoxContainer")
	s.set(stack, "set_h_size_flags", 3)
	s.set(stack, "add_theme_constant_override", "separation", 0)
	name := fmt.Sprintf("Popup ListBox %d", p.Group)
	if err := s.drawTableInnerBackground(root, scroll, stack, style, name, false, &t.report); err != nil {
		s.err = err
		return
	}
	for i := int32(0); i < p.Choice.Count && s.err == nil; i++ {
		item := p.Choice.Rows[i]
		row := s.add(stack, "MarginContainer")
		s.set(row, "set_clip_contents", true)
		background, err := s.drawTableRowBackground(row, style, name, int(i), value.Selected == i, false, &t.report)
		if err != nil {
			s.err = err
			return
		}
		button := s.add(row, "Button")
		if s.err != nil {
			return
		}
		var fail C.x5_win_error
		if C.x5_blank_button(s.w.native, unsafe.Pointer(button), &fail) == 0 {
			s.err = errors.New(C.GoString(&fail.text[0]))
			return
		}
		s.set(button, "set_action_mode", 0)
		s.set(button, "set_toggle_mode", true)
		s.joinChoiceGroup(button, group)
		group.nodes = append(group.nodes, button)
		s.set(button, "set_pressed_no_signal", value.Selected == i)
		s.tree.staticTips.bindControlHelp(s, button, q.NamedStyle, p.Help)
		s.notice(button, "toggled", func() {
			view := scene{w: t.window, tree: t}
			pressed := view.integer(button, "is_pressed") != 0
			if view.err != nil {
				t.inputError = view.err
				return
			}
			if err := background.setSelected(&view, pressed); err != nil {
				t.inputError = err
			}
		})
		content := s.add(row, "MarginContainer")
		s.set(content, "set_mouse_filter", 2)
		for k, edge := range []string{"left", "top", "right", "bottom"} {
			s.set(content, "add_theme_constant_override", "margin_"+edge, m.Content[k]+m.Text[k])
		}
		label := s.add(content, "RichTextLabel")
		s.set(label, "set_mouse_filter", 2)
		s.set(label, "set_use_bbcode", true)
		s.set(label, "set_scroll_active", false)
		s.set(label, "set_fit_content", true)
		s.set(label, "set_autowrap_mode", 3)
		plain := s.setCaption(label, item.Text, 1)
		s.set(button, "set_accessibility_name", plain)
		t.trackForm(button, q, "ListBox", plain, i)
		t.formControls[len(t.formControls)-1].descriptor.Group = p.Group
	}
}
