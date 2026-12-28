// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"reflect"

	"bonasusx5/internal/nap"
)

type PrivateSceneTargetImages struct {
	image                  nap.CurrentTextureSlot
	group                  PrivateSceneRenderTargetGroup
	groupStore             *privateSceneGroupStore
	releasePending         error
	releasePhase           uint8
	initialized, releasing bool
}

func NewPrivateSceneTargetImages() *PrivateSceneTargetImages {
	return &PrivateSceneTargetImages{initialized: true}
}
func (s *PrivateSceneTargetImages) live() error {
	if s == nil || !s.initialized || s.releasing {
		return errors.New("private target image owner is unavailable")
	}
	return nil
}
func (s *PrivateSceneTargetImages) Texture() (nap.CurrentTextureReference, error) {
	if err := s.live(); err != nil {
		return nap.CurrentTextureReference{}, err
	}
	return s.image.Borrow(), nil
}
func (s *PrivateSceneTargetImages) Group() (PrivateSceneRenderTargetGroup, error) {
	if err := s.live(); err != nil {
		return nil, err
	}
	return s.group, nil
}

func (s *PrivateSceneTargetImages) SetRenderedTexture(ref nap.CurrentRenderedTextureReference) error {
	if err := s.live(); err != nil {
		return err
	}
	if s.groupStore != nil {
		return errors.New("private target retains an unfinished group assignment")
	}
	return s.image.Set(ref.Texture())
}

func (s *PrivateSceneTargetImages) SetRenderTargetGroup(ref PrivateSceneRenderTargetGroup) error {
	if err := s.live(); err != nil {
		return err
	}
	if s.groupStore != nil {
		return errors.New("private target group assignment must finish its captured frame")
	}
	if ref != nil {
		physical := reflect.ValueOf(ref)
		if physical.Kind() != reflect.Ptr || physical.IsNil() {
			return errors.New("private target group requires its non-NULL physical pointer")
		}
	}
	if s.group == ref {
		return nil
	}
	f := &privateSceneGroupStore{target: s, old: s.group, incoming: ref}
	s.groupStore = f
	return f.finish()
}

type privateSceneGroupStore struct {
	target        *PrivateSceneTargetImages
	old, incoming PrivateSceneRenderTargetGroup
	pending       error
	phase         uint8
	executing     bool
}

func (f *privateSceneGroupStore) finish() error {
	if f.phase == 3 {
		return nil
	}
	if f.executing || f.target.groupStore != f {
		return errors.New("private target group has no active assignment continuation")
	}
	f.executing = true
	defer func() { f.executing = false }()
	for f.phase < 3 {
		switch f.phase {
		case 0:
			if f.old != nil {
				if err := privateSceneImageCall(&f.pending, f.old.ReleaseCurrentRenderTargetGroup); err != nil {
					return &PrivateSceneImageError{operation: "target+44 old release", cause: err, resume: f.finish}
				}
			}
		case 1:
			f.target.group = f.incoming
		case 2:
			if f.incoming != nil {
				if err := privateSceneImageCall(&f.pending, f.incoming.RetainCurrentRenderTargetGroup); err != nil {
					return &PrivateSceneImageError{operation: "target+44 incoming retain", cause: err, resume: f.finish}
				}
			}
		}
		f.phase++
	}
	f.target.groupStore = nil
	return nil
}

func (s *PrivateSceneTargetImages) Release() error {
	if s == nil || !s.initialized {
		return errors.New("private target image terminal has no owner")
	}
	if s.releasePhase == 2 {
		return nil
	}
	if s.groupStore != nil {
		return errors.New("private target terminal reached an unfinished group assignment")
	}
	s.releasing = true
	for s.releasePhase < 2 {
		var operation func() error
		if s.releasePhase == 0 {
			operation = s.image.Clear
		} else {
			if s.group == nil {
				s.releasePhase++
				continue
			}
			operation = s.group.ReleaseCurrentRenderTargetGroup
		}
		if err := privateSceneImageCall(&s.releasePending, operation); err != nil {
			return &PrivateSceneImageError{operation: "target image group", cause: err, resume: s.Release}
		}
		s.releasePhase++
	}
	return nil
}
