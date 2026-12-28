//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"errors"
)

func ApplyLeaderCommand(p gamecore.Provider, frame *gfc.Frame, screen uint64, w gfc.ScreenWidget, command gfc.LeaderCommand, value int32) error {
	h, e := preMenuOwner(p)
	if e != nil {
		return e
	}
	r := h.privateScenes
	if r == nil {
		return errors.New("missing SDK leader registry")
	}
	if r.failure != nil {
		return r.failure
	}
	owner, ok := r.find(presentation.PrivateSceneIdentity{Frame: frame, Screen: screen, Allocation: w.Allocation()}).(*PrivateLeaderhead)
	if !ok || !owner.constructed || owner.terminal || owner.detached || !owner.attached {
		return errors.New("leader command lost the attached allocation")
	}
	if e = owner.check(); e != nil {
		return e
	}
	switch command {
	case gfc.LeaderMood:
		e = owner.changeMood(value)
	case gfc.LeaderAction:
		e = owner.Action(value)
	default:
		return errors.New("invalid leader command")
	}
	if e != nil {
		r.failure = e
	}
	return e
}

func (s *PrivateLeaderhead) changeMood(value int32) error {
	if s.nested != nil {
		if err := s.nested.changeMood(value); err != nil {
			return err
		}
	}
	if s.foreground == nil {
		return nil
	}
	if value == -1 {
		if s.player != -1 && s.otherPlayer != -1 {
			return &nap.UnsupportedCurrent{Operation: "look up attitude for the active players"}
		}
		return nil
	}
	s.attitude = value
	return nil
}
