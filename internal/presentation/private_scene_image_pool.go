// SPDX-License-Identifier: MIT
package presentation

import (
	"bonasusx5/internal/nap"
	"errors"
)

type PrivateSceneImagePoolProvider interface {
	PrivateSceneImagePool(*nap.EffectIssuer) (*PrivateSceneImagePool, error)
}

type PrivateSceneImagePool struct {
	process  *nap.EffectIssuer
	renderer PrivateSceneImageRenderer
	entries  []*privateSceneImagePoolEntry
	acquire  *PrivateSceneImageAcquire
	sweep    *privateSceneImageSweep
	terminal *privateSceneImagePoolClose
	callers  map[*PrivateSceneTargetAllocation]struct{}
	closed   bool
}

type privateSceneImagePoolEntry struct {
	image         nap.CurrentTextureSlot
	age           float32
	transparent   bool
	terminalPhase uint8
	pending       error
}

func NewPrivateSceneImagePool(process *nap.EffectIssuer, renderer PrivateSceneImageRenderer) (*PrivateSceneImagePool, error) {
	if process == nil || renderer == nil {
		return nil, errors.New("private image pool requires its actual process and image renderer")
	}
	return &PrivateSceneImagePool{process: process, renderer: renderer, callers: make(map[*PrivateSceneTargetAllocation]struct{})}, nil
}

func (p *PrivateSceneImagePool) CheckProcess(process *nap.EffectIssuer) error {
	if p == nil || p.process != process || process == nil || p.closed || p.terminal != nil {
		return errors.New("private image pool lost its live physical process")
	}
	return nil
}
func (p *PrivateSceneImagePool) available() error {
	if p == nil || p.closed || p.terminal != nil || p.acquire != nil || p.sweep != nil {
		return errors.New("private image pool has an unfinished operation or terminal")
	}
	return nil
}

func (p *PrivateSceneImagePool) Acquire(width, height uint32, transparent bool) (*PrivateSceneImageAcquire, error) {
	if err := p.available(); err != nil {
		return nil, err
	}
	f := &PrivateSceneImageAcquire{pool: p, width: width, height: height, transparent: transparent}
	p.acquire = f
	return f, f.finish()
}

type PrivateSceneImageAcquire struct {
	pool                       *PrivateSceneImagePool
	width, height              uint32
	transparent                bool
	index                      int
	entry                      *privateSceneImagePoolEntry
	factory, temporary, result nap.CurrentRenderedTextureReference
	phase                      uint8
	pending, blocked           error
	executing                  bool
}

func (f *PrivateSceneImageAcquire) Texture() (nap.CurrentRenderedTextureReference, error) {
	if f == nil || f.phase != 8 {
		return nap.CurrentRenderedTextureReference{}, errors.New("private pool getter has not completed")
	}
	return f.result, nil
}
func (f *PrivateSceneImageAcquire) stopped(err error) error {
	return &PrivateSceneImageError{operation: "open image pool", cause: err, resume: f.finish}
}
func (f *PrivateSceneImageAcquire) stopRead(err error) error { f.blocked = err; return f.stopped(err) }
func (f *PrivateSceneImageAcquire) finish() error {
	if f.phase == 8 {
		return nil
	}
	if f.executing || f.pool.acquire != f {
		return errors.New("private pool acquire has no active captured call")
	}
	if f.blocked != nil {
		return f.stopped(f.blocked)
	}
	f.executing = true
	defer func() { f.executing = false }()
	for f.phase < 8 {
		switch f.phase {
		case 0:
			for f.index < len(f.pool.entries) {
				e := f.pool.entries[f.index]
				if e == nil {
					return f.stopRead(errors.New("open private pool contains a retired entry"))
				}
				count, err := e.image.Borrow().ReferenceCount()
				if err != nil {
					return f.stopRead(err)
				}
				if count == 1 {
					ref, err := e.image.Borrow().RenderedTexture()
					if err != nil {
						return f.stopRead(err)
					}
					width, height, err := ref.Dimensions()
					if err != nil {
						return f.stopRead(err)
					}
					if width == f.width && height == f.height && e.transparent == f.transparent {
						f.entry = e
						f.phase = 6
						break
					}
				}
				f.index++
			}
			if f.phase == 6 {
				continue
			}
			f.entry = &privateSceneImagePoolEntry{transparent: f.transparent}
			f.phase = 1
		case 1:
			prefs := nap.SourceTexturePreferences{PixelLayout: 2, AlphaFormat: 3, MipMapFormat: 2}
			if f.transparent {
				prefs.AlphaFormat = 2
			}
			var err error
			f.factory, err = f.pool.renderer.CreateCurrentRenderedTexture(f.pool.process, f.width, f.height, prefs)
			if err != nil {

				return f.stopRead(err)
			}
			f.phase = 2
		case 2:
			if err := privateSceneImageCall(&f.pending, func() error { return f.entry.image.Set(f.factory.Texture()) }); err != nil {
				return f.stopped(err)
			}
			f.entry.age = 5
			var err error
			f.temporary, err = f.entry.image.Borrow().RenderedTexture()
			if err != nil {
				return f.stopRead(err)
			}
			f.phase = 3
		case 3:
			if !f.temporary.IsNull() {
				if err := privateSceneImageCall(&f.pending, f.temporary.Retain); err != nil {
					return f.stopped(err)
				}
			}
			f.phase = 4
		case 4:
			if !f.temporary.IsNull() {
				if err := privateSceneImageCall(&f.pending, f.temporary.Release); err != nil {
					return f.stopped(err)
				}
			}
			f.phase = 5
		case 5:
			if f.temporary.IsNull() {
				if err := privateSceneImageCall(&f.pending, f.entry.close); err != nil {
					return f.stopped(err)
				}
				f.entry = nil
				f.phase = 8
			} else {
				f.pool.entries = append(f.pool.entries, f.entry)
				f.phase = 6
			}
		case 6:
			var err error
			f.result, err = f.entry.image.Borrow().RenderedTexture()
			if err != nil {
				return f.stopRead(err)
			}
			f.phase = 7
		case 7:
			if !f.result.IsNull() {
				if err := privateSceneImageCall(&f.pending, f.result.Retain); err != nil {
					return f.stopped(err)
				}
			}
			f.phase = 8
		}
	}
	f.pool.acquire = nil
	return nil
}

func (e *privateSceneImagePoolEntry) close() error {
	for e.terminalPhase < 2 {
		call := e.image.Clear
		if e.terminalPhase == 1 {
			call = e.image.Release
		}
		if err := privateSceneImageCall(&e.pending, call); err != nil {
			return &PrivateSceneImageError{operation: "get pool entry", cause: err, resume: e.close}
		}
		e.terminalPhase++
	}
	return nil
}
