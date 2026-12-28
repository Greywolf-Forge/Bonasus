// SPDX-License-Identifier: MIT
package presentation

import (
	"bonasusx5/internal/nap"
	"errors"
)

type PrivateScenePostprocess struct {
	base                           PrivateSceneTarget
	images                         *PrivateSceneTargetImages
	width, height                  int32
	resolution                     uint32
	enabled, constructed, terminal bool
	failure                        error
	drawing                        *privateScenePostprocessDraw
}

func NewPrivateScenePostprocess(base PrivateSceneTarget, images *PrivateSceneTargetImages,
	width, height int32, resolution uint32, transparent bool,
	versions func() (uint32, uint32, error)) (*PrivateScenePostprocess, error) {
	s := &PrivateScenePostprocess{base: base, images: images, width: width, height: height,
		resolution: resolution, enabled: true}
	if transparent {
		s.enabled = false
		s.constructed = true
		return s, nil
	}
	if versions == nil {
		s.failure = &nap.UnsupportedCurrent{Operation: "post-processing device is unbound"}
		return s, s.failure
	}
	_, pixel, err := versions()
	if err != nil {
		s.failure = err
		return s, err
	}
	if pixel < 20 {
		s.constructed = true
		return s, nil
	}
	s.failure = &nap.UnsupportedCurrent{Operation: "shader ratio and generated pass are unbound"}
	return s, s.failure
}

func (s *PrivateScenePostprocess) live() error {
	if s == nil {
		return errors.New("private postprocess has no owner")
	}
	if s.failure != nil {
		return s.failure
	}
	if !s.constructed || s.terminal {
		return errors.New("private postprocess is not constructed and live")
	}
	return nil
}

func (s *PrivateScenePostprocess) Image() (nap.CurrentTextureReference, error) {
	if err := s.live(); err != nil {
		return nap.CurrentTextureReference{}, err
	}
	return s.images.Texture()
}

func (s *PrivateScenePostprocess) Draw(drawBase func(PrivateSceneTarget) error) error {
	if err := s.live(); err != nil {
		return err
	}
	if drawBase == nil {
		return errors.New("private postprocess base draw receiver is unbound")
	}
	if s.drawing != nil {
		return errors.New("private postprocess retains an unfinished base draw")
	}
	f := &privateScenePostprocessDraw{owner: s, target: s.base, draw: drawBase}
	s.drawing = f
	return f.finish()
}

type privateScenePostprocessDraw struct {
	owner               *PrivateScenePostprocess
	target              PrivateSceneTarget
	draw                func(PrivateSceneTarget) error
	pending             error
	executing, complete bool
}

func (f *privateScenePostprocessDraw) finish() error {
	if f.complete {
		return nil
	}
	if f.executing || f.owner.drawing != f {
		return errors.New("private postprocess draw reentered or lost its caller")
	}
	f.executing = true
	defer func() { f.executing = false }()

	if f.pending != nil {
		return &PrivateSceneImageError{operation: "composite draw stopped", cause: f.pending, resume: f.finish}
	}
	if err := f.draw(f.target); err != nil {
		f.pending = err
		return &PrivateSceneImageError{operation: "composite draw stopped", cause: err, resume: f.finish}
	}
	f.complete = true
	f.owner.drawing = nil
	return nil
}

func (s *PrivateScenePostprocess) UnfinishedDraw() error {
	if s == nil || s.drawing == nil {
		return nil
	}
	return errors.Join(errors.New("private postprocess retains an unfinished base frame"), s.drawing.pending)
}

func (s *PrivateScenePostprocess) Close() error {
	if s == nil {
		return nil
	}
	if s.terminal {
		return nil
	}
	if err := s.live(); err != nil {
		return err
	}
	if s.drawing != nil {
		return errors.New("private postprocess terminal reached an unfinished base draw")
	}
	s.terminal = true
	return nil
}
