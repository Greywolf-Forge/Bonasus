//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/nap"
	"errors"
)

func (s *PrivateMovie) DetachTarget() error {
	if err := s.check(); err != nil {
		return err
	}
	s.detached = true
	return nil
}

func (s *PrivateMovie) Close() error {
	if s == nil {
		return nil
	}
	if err := s.check(); err != nil {
		return err
	}
	return s.unload()
}

func (s *PrivateMovie) unload() (err error) {
	if s.terminal {
		return nil
	}
	if s.failure != nil {
		return errors.Join(&nap.UnsupportedCurrent{Operation: "Movie retains an incomplete payload call"}, s.failure)
	}
	defer func() {
		if err != nil && !s.terminal {
			s.failure = err
		}
	}()
	if s.acquired != nil || s.targetConstruction != nil || !s.constructed || !s.namedWalkComplete || (s.wrapperStarted && !s.wrapperComplete) {
		return errors.Join(&nap.UnsupportedCurrent{Operation: "Movie interrupted constructor retains its actual caller locals"}, s.failure)
	}
	if err := s.postprocess.UnfinishedDraw(); err != nil {
		return err
	}
	for s.terminalPhase < 4 {
		switch s.terminalPhase {
		case 0:
			s.phase = "movie: unregister named inputs"
			if !s.root.Borrow().IsNull() {
				if err := s.host.privateNamedInputs().retirePhysical(s.root.Borrow()); err != nil {
					return err
				}
			}
			s.namedRetired = true
		case 1:
			s.phase = "movie: release target"
			if s.target != 0 {
				if err := s.renderer.DestroyPrivateSceneTarget(s.target); err != nil {
					return err
				}
				s.target = 0
			}
		case 2:
			s.phase = "movie: release post-processing"
			if s.postprocess != nil {
				if err := s.postprocess.Close(); err != nil {
					return err
				}
				s.postprocess = nil
			}
		case 3:
			s.phase = "movie: release root"
			if err := s.root.Clear(); err != nil {
				return err
			}
		}
		s.terminalPhase++
	}
	s.terminal = true
	s.detached = true
	s.phase = "terminal"
	return nil
}
