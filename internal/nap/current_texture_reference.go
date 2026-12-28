// SPDX-License-Identifier: MIT
package nap

import "errors"

type CurrentTextureReference struct {
	source   *currentSourceTexture
	rendered *currentRenderedTexture
	direct   *currentDirect3DTexture
}
type CurrentTextureClass uint8

const (
	CurrentTextureNull CurrentTextureClass = iota
	CurrentTextureSource
	CurrentTextureRendered
	CurrentTextureDirect3D
)

func (r CurrentSourceTextureReference) Texture() CurrentTextureReference {
	return CurrentTextureReference{source: r.source}
}
func (r CurrentRenderedTextureReference) Texture() CurrentTextureReference {
	return CurrentTextureReference{rendered: r.value}
}
func (r CurrentDirect3DTextureReference) Texture() CurrentTextureReference {
	return CurrentTextureReference{direct: r.value}
}
func (r CurrentTextureReference) IsNull() bool {
	return r.source == nil && r.rendered == nil && r.direct == nil
}
func (r CurrentTextureReference) multipleAllocations() bool {
	return r.source != nil && (r.rendered != nil || r.direct != nil) || r.rendered != nil && r.direct != nil
}
func (r CurrentTextureReference) live() error {
	if r.multipleAllocations() {
		return unsupportedCurrent("NiTexture borrow names multiple allocations")
	}
	if r.source != nil {
		_, err := (CurrentSourceTextureReference{source: r.source}).live()
		return err
	}
	if r.rendered != nil {
		_, err := (CurrentRenderedTextureReference{value: r.rendered}).live()
		return err
	}
	if r.direct != nil {
		_, err := (CurrentDirect3DTextureReference{value: r.direct}).live()
		return err
	}
	return nil
}
func (r CurrentTextureReference) Class() (CurrentTextureClass, error) {
	if err := r.live(); err != nil {
		return CurrentTextureNull, err
	}
	if r.source != nil {
		return CurrentTextureSource, nil
	}
	if r.rendered != nil {
		return CurrentTextureRendered, nil
	}
	if r.direct != nil {
		return CurrentTextureDirect3D, nil
	}
	return CurrentTextureNull, nil
}
func (r CurrentTextureReference) SourceTexture() (CurrentSourceTextureReference, error) {
	if r.direct != nil {
		return CurrentSourceTextureReference{}, unsupportedCurrent("NiDX9Direct3DTexture is not a SOURCE texture")
	}
	if r.rendered != nil {
		return CurrentSourceTextureReference{}, unsupportedCurrent("NiRenderedTexture is not a SOURCE texture")
	}
	if err := r.live(); err != nil {
		return CurrentSourceTextureReference{}, err
	}
	return CurrentSourceTextureReference{source: r.source}, nil
}
func (r CurrentTextureReference) RenderedTexture() (CurrentRenderedTextureReference, error) {
	if r.direct != nil {
		return CurrentRenderedTextureReference{}, unsupportedCurrent("NiDX9Direct3DTexture is not a rendered texture")
	}
	if r.source != nil {
		return CurrentRenderedTextureReference{}, unsupportedCurrent("NiSourceTexture is not a rendered texture")
	}
	if err := r.live(); err != nil {
		return CurrentRenderedTextureReference{}, err
	}
	return CurrentRenderedTextureReference{value: r.rendered}, nil
}
func (r CurrentTextureReference) Direct3DTexture() (CurrentDirect3DTextureReference, error) {
	if r.source != nil || r.rendered != nil {
		return CurrentDirect3DTextureReference{}, unsupportedCurrent("NiTexture is not NiDX9Direct3DTexture")
	}
	if err := r.live(); err != nil {
		return CurrentDirect3DTextureReference{}, err
	}
	return CurrentDirect3DTextureReference{value: r.direct}, nil
}
func (r CurrentTextureReference) ReferenceCount() (uint32, error) {
	if r.multipleAllocations() {
		return 0, unsupportedCurrent("invalid NiTexture borrow")
	}
	if r.source != nil {
		return r.source.references, nil
	}
	if r.rendered != nil {
		return r.rendered.life.references, nil
	}
	if r.direct != nil {
		return r.direct.life.references, nil
	}
	return 0, nil
}
func (r CurrentTextureReference) Retain() error {
	if err := r.live(); err != nil {
		return err
	}
	if r.source != nil {
		r.source.references++
		return nil
	}
	if r.rendered != nil {
		return r.rendered.life.retain()
	}
	if r.direct != nil {
		return r.direct.life.retain()
	}
	return nil
}
func (r CurrentTextureReference) Release() error {
	if r.multipleAllocations() {
		return unsupportedCurrent("invalid NiTexture borrow")
	}
	if r.source != nil {
		return r.source.release()
	}
	if r.rendered != nil {
		return (CurrentRenderedTextureReference{value: r.rendered}).Release()
	}
	if r.direct != nil {
		return (CurrentDirect3DTextureReference{value: r.direct}).Release()
	}
	return nil
}

type CurrentTextureSlot struct {
	source              *currentSourceTexture
	rendered            *currentRenderedTexture
	direct              *currentDirect3DTexture
	pending             *currentTextureOwnerStore
	releasing, released bool
}
type currentTextureOwnerStore struct {
	old, incoming CurrentTextureReference
	phase         uint8
	executing     bool
	after         func()
}

func (s *CurrentTextureSlot) Borrow() CurrentTextureReference {
	if s == nil {
		return CurrentTextureReference{}
	}
	return CurrentTextureReference{source: s.source, rendered: s.rendered, direct: s.direct}
}
func (s *CurrentTextureSlot) finishStore(f *currentTextureOwnerStore) error {
	if f.phase == 0 {
		if err := f.old.Release(); err != nil {
			return err
		}
		f.phase = 1
	}
	if f.phase == 1 {
		s.source, s.rendered, s.direct = f.incoming.source, f.incoming.rendered, f.incoming.direct
		f.phase = 2
	}
	if f.phase == 2 {
		if err := f.incoming.Retain(); err != nil {
			return err
		}
		f.phase = 3
	}
	if f.phase == 3 {
		if f.after != nil {
			f.after()
		}
		f.phase = 4
	}
	s.pending = nil
	return nil
}
func (s *CurrentTextureSlot) resumeStore(f *currentTextureOwnerStore) error {
	if f.phase == 4 {
		return nil
	}
	if s.pending != f || f.executing {
		return unsupportedCurrent("NiTexture assignment has no resumable frame at this call site")
	}
	f.executing = true
	err := s.finishStore(f)
	f.executing = false
	return textureCallError("NiTexture assignment", err, func() error { return s.resumeStore(f) })
}
func (s *CurrentTextureSlot) Set(r CurrentTextureReference) error { return s.set(r, nil) }
func (s *CurrentTextureSlot) set(r CurrentTextureReference, after func()) error {
	if s == nil || s.releasing || s.released {
		return unsupportedCurrent("NiTexture owning location is unavailable")
	}
	if r.multipleAllocations() {
		return unsupportedCurrent("NiTexture incoming borrow names multiple allocations")
	}
	if s.pending != nil {
		if s.pending.incoming != r {
			return unsupportedCurrent("NiTexture assignment must finish its captured incoming before another assignment")
		}
		return s.resumeStore(s.pending)
	}
	if s.Borrow() == r {
		if after != nil {
			after()
		}
		return nil
	}
	f := &currentTextureOwnerStore{old: s.Borrow(), incoming: r, after: after}
	s.pending = f
	return s.resumeStore(f)
}
func (s *CurrentTextureSlot) Clear() error { return s.Set(CurrentTextureReference{}) }
func (s *CurrentTextureSlot) Release() error {
	if s == nil {
		return errors.New("nil NiTexture owning location")
	}
	if s.released {
		return nil
	}
	if s.pending != nil {
		if err := s.resumeStore(s.pending); err != nil {
			return textureCallError("NiTexture member", err, s.Release)
		}
	}
	s.releasing = true
	if err := s.Borrow().Release(); err != nil {
		return textureCallError("NiTexture member", err, s.Release)
	}
	s.released = true
	return nil
}

type CurrentTextureCallError struct {
	operation string
	cause     error
	resume    func() error
}

func (e *CurrentTextureCallError) Error() string { return e.operation + ": " + e.cause.Error() }
func (e *CurrentTextureCallError) Unwrap() error { return e.cause }
func (e *CurrentTextureCallError) Resume() error { return e.resume() }
func textureCallError(operation string, err error, resume func() error) error {
	if err == nil {
		return nil
	}
	return &CurrentTextureCallError{operation: operation, cause: err, resume: resume}
}

type currentTextureCallback struct{ pending error }

func (c *currentTextureCallback) call(fn func() error) error {
	var err error
	if c.pending != nil {
		resume, ok := c.pending.(interface{ Resume() error })
		if !ok {
			return c.pending
		}
		err = resume.Resume()
	} else {
		err = fn()
	}
	c.pending = err
	return err
}
