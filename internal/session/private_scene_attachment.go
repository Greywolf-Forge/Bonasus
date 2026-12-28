//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/nap"
)

type privateSceneAttachment struct {
	path              string
	scale             float32
	output            *nap.CurrentAsset
	origin            *nap.CurrentImport
	child             nap.CurrentAVReference
	phase             string
	started, complete bool
	failure           error
}

func (s *PrivateScene) AppendSourceAttachment(path string, scale float32) error {
	if err := s.check(); err != nil {
		return err
	}
	if s.failure != nil {
		return s.failure
	}
	if s.terminal || s.detached || !s.constructed {
		return errors.New("private attachment has no completed live scene")
	}
	if s.attachment != nil {
		return errors.Join(errors.New("private attachment retains its interrupted source call"), s.attachment.failure)
	}
	call := &privateSceneAttachment{path: path, scale: scale}
	s.attachment = call
	if err := call.run(s); err != nil {
		call.failure = fmt.Errorf("PrivateScene attachment %s: %w", call.phase, err)
		s.phase, s.failure = call.phase, call.failure
		return call.failure
	}
	s.attachment = nil
	return nil
}

func (f *privateSceneAttachment) run(s *PrivateScene) (err error) {
	if f.started {
		return errors.Join(errors.New("scene attachment: cannot restart an incomplete attachment"), f.failure)
	}
	f.started = true
	defer func() {
		if err != nil {
			f.failure = err
		}
	}()
	f.phase = "scene attachment: acquire child"
	f.output, err = s.assets.Acquire(f.path, 0x24)
	if err != nil {
		return err
	}
	if f.output == nil || f.output.Origin == nil {
		return errors.New("scene attachment: acquired a null child")
	}
	f.phase = "scene attachment: adopt scene"
	f.origin, err = s.tree.AdoptCurrent(f.output.Origin)
	if err != nil {
		return err
	}
	f.child, err = f.output.RootReference()
	if err != nil {
		return err
	}
	f.phase = "scene attachment: read scale magnitude"

	if err = f.child.StoreMeshUpdateLocalScale(math.Float32frombits(math.Float32bits(f.scale) & 0x7fffffff)); err != nil {
		return err
	}
	tree, child, err := f.child.Resolve()
	if err != nil {
		return err
	}
	if tree != s.tree {
		return errors.New("scene attachment: child left its scene")
	}
	f.phase = "scene attachment: attach art"
	art, err := s.artRoot()
	if err != nil {
		return err
	}
	if err = s.tree.Attach(art, child, false); err != nil {
		return err
	}
	f.phase = "scene attachment: update art"

	if err = s.art.Borrow().Update(0, true); err != nil {
		return err
	}
	f.phase = "scene attachment: update art effects"
	art, err = s.artRoot()
	if err != nil {
		return err
	}
	if err = s.tree.RefreshLightScopes(art); err != nil {
		return err
	}
	f.phase = "scene attachment: release local child"
	if err = f.output.ReleaseRoot(); err != nil {
		return err
	}
	f.output = nil
	f.complete = true
	return nil
}
