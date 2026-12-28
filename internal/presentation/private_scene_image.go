// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"

	"bonasusx5/internal/nap"
)

type PrivateSceneRenderTargetGroup interface {
	RetainCurrentRenderTargetGroup() error
	ReleaseCurrentRenderTargetGroup() error
}

type PrivateSceneImageRenderer interface {
	CreateCurrentRenderedTexture(process *nap.EffectIssuer, width, height uint32, preferences nap.SourceTexturePreferences) (nap.CurrentRenderedTextureReference, error)
	CreatePrivateSceneRenderTargetGroup(buffer nap.Current2DBufferReference, useDefaultDepthStencil, createCompatibleDepthStencil bool) (PrivateSceneRenderTargetGroup, error)
}

type PrivateSceneImageMember struct {
	image               nap.CurrentTextureSlot
	pending             *privateSceneImageSet
	releasePending      error
	releasing, released bool
}

func (m *PrivateSceneImageMember) Borrow() nap.CurrentTextureReference {
	if m == nil {
		return nap.CurrentTextureReference{}
	}
	return m.image.Borrow()
}

func (m *PrivateSceneImageMember) Pending() bool { return m != nil && m.pending != nil }

func (m *PrivateSceneImageMember) SetOwned(incoming nap.CurrentTextureReference) error {
	if m == nil || m.releasing || m.released {
		return errors.New("private image member is unavailable")
	}
	if m.pending != nil {
		return errors.New("private image setter retains its unfinished owning argument")
	}
	f := &privateSceneImageSet{member: m, incoming: incoming}
	m.pending = f
	return f.finish()
}

type privateSceneImageSet struct {
	member    *PrivateSceneImageMember
	incoming  nap.CurrentTextureReference
	phase     uint8
	pending   error
	executing bool
}

func (f *privateSceneImageSet) finish() error {
	if f.phase == 2 {
		return nil
	}
	if f.executing || f.member.pending != f {
		return errors.New("private image setter has no active continuation")
	}
	f.executing = true
	defer func() { f.executing = false }()
	for f.phase < 2 {
		var operation func() error
		if f.phase == 0 {
			operation = func() error { return f.member.image.Set(f.incoming) }
		} else {
			operation = f.incoming.Release
		}
		if err := privateSceneImageCall(&f.pending, operation); err != nil {
			return &PrivateSceneImageError{operation: "leader image", cause: err, resume: f.finish}
		}
		f.phase++
	}
	f.member.pending = nil
	return nil
}

func (m *PrivateSceneImageMember) Release() error {
	if m == nil {
		return errors.New("nil private image member")
	}
	if m.released {
		return nil
	}
	if m.pending != nil {
		return errors.New("private image terminal reached an unfinished setter")
	}
	m.releasing = true
	if err := privateSceneImageCall(&m.releasePending, m.image.Release); err != nil {
		return &PrivateSceneImageError{operation: "leader image slot", cause: err, resume: m.Release}
	}
	m.released = true
	return nil
}

type PrivateSceneImageError struct {
	operation string
	cause     error
	resume    func() error
}

func (e *PrivateSceneImageError) Error() string { return e.operation + ": " + e.cause.Error() }
func (e *PrivateSceneImageError) Unwrap() error { return e.cause }
func (e *PrivateSceneImageError) Resume() error { return e.resume() }

func privateSceneImageCall(pending *error, call func() error) error {
	if *pending != nil {
		next, ok := (*pending).(interface{ Resume() error })
		if !ok {
			return *pending
		}
		*pending = next.Resume()
	} else {
		*pending = call()
	}
	return *pending
}
