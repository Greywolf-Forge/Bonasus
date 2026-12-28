//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (s *PrivateLeaderhead) sceneRoot() (int, error) {
	tree, root, err := s.root.Borrow().Resolve()
	if err != nil {
		return -1, err
	}
	if tree != s.tree {
		return -1, errors.New("Leaderhead root left its physical namespace")
	}
	return root, nil
}

func (s *PrivateLeaderhead) updateRoot() error {
	root, err := s.sceneRoot()
	if err != nil {
		return err
	}
	return s.tree.Update(root, nap.CurrentUpdate{Time: s.elapsed, VisitHidden: true, Controllers: true})
}

func (s *PrivateLeaderhead) Advance(seconds float32) (err error) {
	if err = s.check(); err != nil {
		return err
	}
	if s.failure != nil {
		return s.failure
	}
	if !s.constructed || s.terminal || s.detached {
		return errors.New("Leaderhead TIME requires its completed live owner")
	}
	defer func() {
		if err != nil {
			s.failure = fmt.Errorf("PrivateLeaderhead %s: %w", s.phase, err)
			err = s.failure
		}
	}()
	return s.advance(seconds)
}

func (s *PrivateLeaderhead) advance(seconds float32) error {
	if s.nested != nil {
		if err := s.nested.advance(seconds); err != nil {
			return err
		}
	}
	if s.foreground == nil {
		return nil
	}
	process := s.host.privateLeaderProcess
	if s.nested == nil && s.leader == process.leader {
		if s.flag21 {
			s.flag21 = false
			for s.elapsed < process.time {
				s.elapsed += float32(.5)
				if err := s.advanceActors(); err != nil {
					return err
				}
				if err := s.updateRoot(); err != nil {
					return err
				}
			}
		}
		process.time = s.elapsed
	}
	if seconds < 0 {
		seconds = 0
	}
	if seconds > float32(.2) {
		seconds = float32(.2)
	}

	s.elapsed += seconds
	if err := s.advanceActors(); err != nil {
		return err
	}
	if err := s.updateRoot(); err != nil {
		return err
	}
	s.phase = "leader view: publish shader metadata"
	if err := s.host.privateNamedInputs().publishPhysical(s.root.Borrow(), s.assets.UpdateShaderGlobal); err != nil {
		return err
	}
	s.phase = "leader view: render post-processing pass"
	return s.postprocess.Draw(func(target presentation.PrivateSceneTarget) error {
		return drawImportedPrivateSceneTarget(s.renderer, target, s.root.Borrow(), s.camera)
	})
}

func (s *PrivateLeaderhead) pointer() (bool, error) {
	if err := s.check(); err != nil {
		return false, err
	}
	if !s.constructed || !s.attached || s.detached || s.terminal {
		return false, errors.New("Leaderhead pointer lost its attached physical owner")
	}
	return false, nil
}
