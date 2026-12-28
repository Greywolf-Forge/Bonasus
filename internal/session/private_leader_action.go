//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
)

func leaderRequest(request, attitude int32) int32 {
	if request == 0 && (attitude == 0 || attitude == 1) {
		request = -1
	}
	return request
}
func privateLeaderActionID(request, attitude int32, family bool) int32 {
	request = leaderRequest(request, attitude)
	if request != -1 {
		return request
	}
	if family {
		return (attitude + 1) * 1000
	}
	if uint32(attitude) < 5 {
		return 5 - attitude
	}
	return 0
}

func (s *PrivateLeaderhead) Action(request int32) error {
	if err := s.check(); err != nil {
		return err
	}
	if s.terminal {
		return errors.New("private leader action after terminal")
	}
	return s.action(request)
}

func (s *PrivateLeaderhead) action(request int32) error {
	if s.nested != nil {
		if err := s.nested.action(request); err != nil {
			return err
		}
	}
	if s.foreground == nil {
		return nil
	}
	if !s.explicitAttitude {
		value, err := s.playerValue(true)
		if err != nil {
			return err
		}
		s.attitude = value
	}
	mapped := privateLeaderActionID(request, s.attitude, s.family)
	_, err := s.foreground.SelectSequence(uint16(mapped), s.foreground.RegisterText())
	return err
}

type privateLeaderCallback struct {
	owner         *PrivateLeaderhead
	registrations []uint64
}

func (c *privateLeaderCallback) receive(_ nap.CurrentAnimationEvent) error {
	if c == nil || c.owner == nil {
		return errors.New("Leaderhead callback lost its owner")
	}
	if err := c.owner.check(); err != nil {
		return err
	}
	return c.owner.action(-1)
}

func (s *PrivateLeaderhead) bindEndCallback() error {
	s.phase = "leader view: get callback owner"
	if s.foreground == nil || s.callback != nil {
		return errors.New("Leaderhead end callback requires its single foreground owner")
	}
	s.callback = &privateLeaderCallback{owner: s}

	count, err := s.queries.animationTypeCount()
	if err != nil {
		return err
	}
	for index := int32(0); index < count; {
		s.phase = "leader view: register animation end event"
		id, err := s.foreground.Actor().RegisterEvent(nap.CurrentEventRegistration{
			Kind: nap.CurrentTextEvent, Sequence: uint16(index), Text: "end",
		})
		if err != nil {
			return err
		}
		s.callback.registrations = append(s.callback.registrations, id)
		index++
		count, err = s.queries.animationTypeCount()
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *PrivateLeaderhead) advanceActors() error {
	if s.foreground == nil {
		return errors.New("Leaderhead advance has no foreground")
	}
	var receive func(nap.CurrentAnimationEvent) error
	if s.callback != nil {
		receive = s.callback.receive
	}
	if err := s.foreground.Actor().AdvanceWithReceiver(float64(s.elapsed), receive); err != nil {
		return err
	}
	if s.background != nil {
		if err := s.background.Actor().AdvanceWithReceiver(float64(s.elapsed), nil); err != nil {
			return err
		}
	}
	return nil
}
