// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"fmt"
)

type LeaderCommand uint8

const (
	LeaderMood LeaderCommand = iota
	LeaderAction
)

func (o *Owner) leaderCommand(s *Screen, name, method string, value int32) error {
	pos, ok := s.named[name]
	if !ok || name == "" {
		return nil
	}
	widget := s.Widgets[pos]
	if widget.Kind != "Leaderhead" {
		return nil
	}
	var command LeaderCommand
	switch method {
	case "setLeaderheadMood":
		command = LeaderMood
	case "performLeaderheadAction":
		command = LeaderAction
	case "leaderheadKeyInput":

		return nil
	default:
		return errors.New("unknown leader command")
	}
	m := o.privateModels
	if !widget.UsesSDKPrivateScene() && m != nil && m.PortraitAction != nil && widget.Art != "" {

		if widget.LeaderMotion == nil {
			return nil
		}
		if command == LeaderMood {
			if value != -1 {
				s.Widgets[pos].Attitude = value
			}
			return nil
		}
		old := widget.LeaderMotion
		next := m.PortraitAction(old.PortraitRig, value, widget.Attitude, old.Revision+1)
		s.Widgets[pos].LeaderMotion = &next
		o.repaint(s.handle, pos)
		return nil
	}
	if !widget.UsesSDKPrivateScene() || m == nil || m.Leader == nil {
		return fmt.Errorf("leader command requires a live SDK leader scene (screen=%d allocation=%d method=%s value=%d)", s.handle, widget.Allocation(), method, value)
	}
	if err := m.Leader(m.frame, s.handle, widget, command, value); err != nil {
		m.failure = err
		return o.activity.reject(err)
	}
	m.changed = true
	return nil
}
