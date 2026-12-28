//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"errors"
)

type tabRadioGroup struct {
	source      gfc.ControlSource
	members     []*tabValueControl
	shown, sent int32
}

func (g *tabRadioGroup) needsPaint(selection int32, source *gfc.ControlSource) bool {
	if source == &g.source && selection != g.sent {
		return false
	}
	if selection == g.shown {
		return false
	}
	return true
}

func (s *scene) paintRadio(g *tabRadioGroup, selection int32) {
	for _, member := range g.members {
		s.set(member.node, "set_pressed_no_signal", member.choice == selection)
		if member.toggle != nil {
			s.err = errors.Join(s.err, member.toggle.refreshCaption(s))
		}
	}
}

func (t *DialogTree) activateRadio(control *tabValueControl, input *gfc.Input) (bool, error) {
	g := control.radio
	s := scene{w: t.window}
	if g.shown == control.choice {

		s.set(control.node, "set_pressed_no_signal", true)
		if control.toggle != nil {
			s.err = errors.Join(s.err, control.toggle.refreshCaption(&s))
		}
		return false, s.err
	}
	s.paintRadio(g, control.choice)
	if s.err != nil {
		return false, s.err
	}
	g.shown, g.sent = control.choice, control.choice
	input.Value = 1
	input.ControlSource = &g.source
	return true, nil
}
