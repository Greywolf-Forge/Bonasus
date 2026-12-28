//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"errors"
	"fmt"
)

func (s *PrivateMovie) Advance(seconds float32) (err error) {
	if err = s.check(); err != nil {
		return err
	}
	return s.advancePayload(seconds)
}

func (s *PrivateMovie) advancePayload(seconds float32) (err error) {
	if s.failure != nil {
		return s.failure
	}
	if !s.constructed || s.terminal || s.detached {
		return errors.New("Movie TIME requires its completed live constructor")
	}
	defer func() {
		if err != nil {
			s.failure = fmt.Errorf("PrivateMovie %s: %w", s.phase, err)
			err = s.failure
		}
	}()
	return s.advance(seconds)
}
func (s *PrivateMovie) advance(seconds float32) error {
	s.phase = "movie: store elapsed time"
	s.elapsed += seconds
	if s.root.Borrow().IsNull() {
		return nil
	}
	root, err := s.sceneRoot()
	if err != nil {
		return err
	}
	s.phase = "movie: advance root"
	if err = s.tree.UpdateAndParents(root, nap.CurrentUpdate{Time: s.elapsed, VisitHidden: true, Controllers: true}); err != nil {
		return err
	}
	s.phase = "movie: publish named inputs"
	if err = s.host.privateNamedInputs().publishPhysical(s.root.Borrow(), s.assets.UpdateShaderGlobal); err != nil {
		return err
	}
	s.phase = "movie: post-process frame"
	return s.postprocess.Draw(func(target presentation.PrivateSceneTarget) error {
		return drawImportedPrivateSceneTarget(s.renderer, target, s.root.Borrow(), s.camera)
	})
}
