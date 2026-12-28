//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "texture.h"
*/
import "C"

import (
	"bonasusx5/internal/gfc"
	"errors"
	"fmt"
	"image"
	"runtime/cgo"
	"unsafe"
)

type formChoiceGroup struct {
	source gfc.PopupElement
	nodes  []nodeRef
}

func (group *formChoiceGroup) read(s *scene) gfc.PopupChoiceAnswer {
	var value gfc.PopupChoiceAnswer
	exclusive := group.source.Kind != "CheckBoxes"
	if exclusive {
		value.Selected = -1
	} else {
		value.Checked = make([]bool, len(group.nodes))
	}
	for i, n := range group.nodes {
		pressed := s.integer(n, "is_pressed") != 0
		if !exclusive {
			value.Checked[i] = pressed
		} else if pressed {
			if value.Selected != -1 {
				s.err = fmt.Errorf("multiple selected rows in %s group %d", group.source.Kind, group.source.Group)
				return value
			}
			value.Selected = int32(i)
		}
	}
	return value
}

func (bound *signalTarget) collectChoices(input *gfc.Input) bool {
	t := bound.popup
	if t == nil {
		return true
	}
	if !t.alive() {
		return false
	}
	if len(t.choiceGroups[input.Dialog]) == 0 {
		return true
	}
	s := scene{w: t.window, tree: t}
	input.Choices = make(map[int]gfc.PopupChoiceAnswer, len(t.choiceGroups[input.Dialog]))
	for slot, group := range t.choiceGroups[input.Dialog] {
		input.Choices[slot] = group.read(&s)
		if s.err != nil {
			t.inputError = s.err
			return false
		}
	}
	return true
}

type formToggleRow struct {
	caption   *tabToggleCaption
	preferred image.Point
}

func (t *DialogTree) formToggleOwner() toggleVisualOwner {
	return toggleVisualOwner{
		current: func() bool { return t.current() && t.inputError == nil },
		scene:   func() scene { return scene{w: t.window, tree: t} },
		fail: func(view *scene, err error) {
			if e := errors.Join(err, view.err); e != nil && t.inputError == nil {
				t.inputError = e
			}
		},
		keepSignal: func(h cgo.Handle) { t.textSignals = append(t.textSignals, h) },
	}
}

func (s *scene) drawChoiceGroup(parent nodeRef, t, old *DialogTree, q gfc.PopupForm, slot int, p gfc.PopupElement, rows []formToggleRow) {
	if p.Choice == nil {
		s.err = fmt.Errorf("missing %s descriptor", p.Kind)
		return
	}
	group, value := s.beginChoiceGroup(t, old, q, slot, p)
	radio := p.Kind == "RadioButtons"
	box := s.add(parent, "VBoxContainer")
	flags := 4
	if q.SDKBuilt {

		switch p.Align {
		case 0:
			flags = 0
		case 1:
		case 2:
			flags = 8
		case 3:
			flags = 1
		default:
			s.err = fmt.Errorf("unknown popup choice layout %d", p.Align)
			return
		}
	}
	s.set(box, "set_h_size_flags", flags)
	s.set(box, "add_theme_constant_override", "separation", 0)
	if len(rows) != int(p.Choice.Count) {
		s.err = fmt.Errorf("missing %s popup row measurements", p.Kind)
		return
	}
	owner := t.formToggleOwner()
	for i := int32(0); i < p.Choice.Count && s.err == nil; i++ {
		row := p.Choice.Rows[i]
		n := s.add(box, "CheckBox")
		if radio {
			s.joinChoiceGroup(n, group)
		}
		if s.err != nil {
			return
		}
		group.nodes = append(group.nodes, n)
		if s.err = s.tabToggleMetrics(n, p.Choice.Style); s.err != nil {
			return
		}
		skin, err := s.bindOwnedToggleSkin(n, p.Choice.Style, radio, n, owner)
		if err != nil {
			s.err = err
			return
		}
		t.buttons = append(t.buttons, &buttonVisual{control: n, toggle: skin})
		if err = skin.mountPreparedCaption(s, rows[i].caption, rows[i].preferred, true, owner); err != nil {
			s.err = err
			return
		}
		s.tree.staticTips.bindControlHelp(s, n, q.NamedStyle, row.Help)
		pressed := radio && value.Selected == i || !radio && value.Checked != nil && value.Checked[i]
		s.set(n, "set_pressed_no_signal", pressed)
		t.trackForm(n, q, p.Kind, row.Text, i)
		t.formControls[len(t.formControls)-1].descriptor.Group = p.Group
	}
}

func (s *scene) beginChoiceGroup(t, old *DialogTree, q gfc.PopupForm, slot int, p gfc.PopupElement) (*formChoiceGroup, gfc.PopupChoiceAnswer) {
	id := q.Handle()
	group := &formChoiceGroup{source: p}
	if t.choiceGroups == nil {
		t.choiceGroups = make(map[uint64]map[int]*formChoiceGroup)
	}
	if t.choiceGroups[id] == nil {
		t.choiceGroups[id] = make(map[int]*formChoiceGroup)
	}
	t.choiceGroups[id][slot] = group
	value := p.InitialChoice()
	if old != nil {
		if prior := old.choiceGroups[id][slot]; prior != nil && p.SameChoice(prior.source) {
			value = prior.read(s)
		}
	}
	return group, value
}

func (s *scene) joinChoiceGroup(n nodeRef, group *formChoiceGroup) {
	if len(group.nodes) == 0 {
		var failure C.x5_win_error
		if C.x5_button_new_group(s.w.native, unsafe.Pointer(n), &failure) == 0 {
			s.err = errors.New(C.GoString(&failure.text[0]))
			return
		}
	} else {
		s.copyProperty(group.nodes[0], "get_button_group", n, "set_button_group")
	}
}
