//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
)

type sourceOnscreenColorState struct {
	rootObject, viewport, textureObject, texture uint64
	width, height                                uint32
	backend                                      int32
}

func (v sourceOnscreenColorState) valid() bool {
	return v.rootObject != 0 && v.viewport != 0 && v.textureObject != 0 &&
		v.texture != 0 && v.width != 0 && v.height != 0
}

type sourceOnscreenColorLease interface {
	checkSourceOnscreenColor() error
	observeSourceOnscreenColor() (sourceOnscreenColorState, error)
	releaseSourceOnscreenColor() error
}

type sourceRendererOnscreenGroup struct {
	renderer                             *sourceRendererFrameOwner
	identity                             sourceOnscreenColorState
	buffer                               nap.Current2DBufferReference
	data                                 *sourceOnscreenBufferData
	attachPending, bufferPending         error
	invalid                              error
	bufferHeld, attached, releaseStarted bool
	ready, closing, retiring, retired    bool
}

type sourceOnscreenBufferData struct {
	group      *sourceRendererOnscreenGroup
	native     sourceOnscreenColorLease
	references uint32
	pending    error
	retiring   bool
	retired    bool
}

func (r *sourceRendererFrameOwner) currentOnscreenOwner() error {
	if r == nil || r.window == nil || r.retired ||
		r.window.sourceRendererFrame != r || r.window.sourceRendererFrameBinding != r {
		return errors.New("onscreen buffer has no current Window renderer owner")
	}
	return nil
}

func (r *sourceRendererFrameOwner) initializeOnscreenColor(lease sourceOnscreenColorLease, state sourceOnscreenColorState, observed error) (err error) {
	if r == nil || r.onscreenInitialized {
		return errors.New("onscreen buffer constructor was already reached or has no renderer")
	}
	r.onscreenInitialized = true
	return r.bindOnscreenColor(lease, state, observed)
}

func (r *sourceRendererFrameOwner) bindOnscreenColor(lease sourceOnscreenColorLease, state sourceOnscreenColorState, observed error) (err error) {
	defer func() {
		if err != nil {
			r.onscreenBindError = err
		}
	}()
	if lease == nil {
		return errors.Join(observed, errors.New("actual root onscreen texture was not acquired"))
	}
	g := &sourceRendererOnscreenGroup{renderer: r, identity: state}
	g.data = &sourceOnscreenBufferData{group: g, native: lease}
	r.rootOnscreen = g
	if err = errors.Join(observed, r.currentOnscreenOwner(), lease.checkSourceOnscreenColor()); err != nil {
		return err
	}
	if !state.valid() {
		return errors.New("actual root onscreen texture has no complete identity or DWORD extent")
	}
	g.buffer = nap.NewCurrent2DBuffer(state.width, state.height)
	if err = g.buffer.Retain(); err != nil {
		return err
	}
	g.bufferHeld = true
	g.attachPending = g.buffer.SetRendererData(g.data)
	if g.attachPending != nil {
		return g.attachPending
	}
	g.attached, g.ready = true, true

	r.lastOnscreen = g
	return nil
}

func (w *Window) BorrowCurrentOnscreenColorBuffer() (nap.Current2DBufferReference, error) {
	if err := w.check(); err != nil {
		return nap.Current2DBufferReference{}, err
	}
	return w.sourceRendererFrame.borrowOnscreenColor()
}

func (r *sourceRendererFrameOwner) borrowOnscreenColor() (nap.Current2DBufferReference, error) {
	var zero nap.Current2DBufferReference
	if err := r.currentOnscreenOwner(); err != nil {
		return zero, err
	}
	g := r.lastOnscreen
	if g == nil || g != r.rootOnscreen || !g.ready || g.closing || g.retiring || g.retired {
		return zero, errors.Join(r.onscreenBindError, errors.New("last onscreen group has no admitted live Buffer(0)"))
	}
	if g.invalid != nil {
		return zero, g.invalid
	}
	if g.data.retiring || g.data.references == 0 {
		g.invalid = errors.New("onscreen renderer data is no longer an attached live owner")
		return zero, g.invalid
	}
	if err := g.data.check(); err != nil {
		g.invalid = err
		return zero, err
	}
	actual, err := g.data.native.observeSourceOnscreenColor()
	if err == nil {
		err = r.currentOnscreenOwner()
		if err == nil && (r.lastOnscreen != g || r.rootOnscreen != g || g.closing || g.retired) {
			err = errors.New("onscreen owner changed during the actual texture observation")
		}
	}
	if err == nil && actual != g.identity {
		err = errors.New("root onscreen identity or extent changed; resize/replacement lifecycle is not bound")
	}
	if err != nil {
		g.invalid = err
		return zero, err
	}
	data, err := g.buffer.RendererData()
	if err == nil && data != g.data {
		err = errors.New("root onscreen Buffer(0) lost its actual renderer data")
	}
	if err == nil {
		var width, height uint32
		width, height, err = g.buffer.Dimensions()
		if err == nil && (width != actual.width || height != actual.height) {
			err = errors.New("root onscreen buffer fields differ from the actual native texture")
		}
	}
	if err != nil {
		g.invalid = err
		return zero, err
	}
	return g.buffer, nil
}

func (d *sourceOnscreenBufferData) check() error {
	if d == nil || d.group == nil || d.native == nil || d.retired {
		return errors.New("onscreen renderer data has no live native lease")
	}
	if err := d.group.renderer.currentOnscreenOwner(); err != nil {
		return err
	}
	return d.native.checkSourceOnscreenColor()
}

func (d *sourceOnscreenBufferData) RetainCurrentBufferData() error {
	if err := d.check(); err != nil {
		return &privateImageError{err, d.RetainCurrentBufferData}
	}
	if d.retiring || d.group.retiring || d.references == math.MaxUint32 {
		return errors.New("onscreen renderer data is retiring or its references are exhausted")
	}
	d.references++
	return nil
}

func (d *sourceOnscreenBufferData) ReleaseCurrentBufferData() error {
	if d != nil && d.retired {
		return nil
	}
	if err := d.check(); err != nil {
		return &privateImageError{err, d.ReleaseCurrentBufferData}
	}
	if !d.retiring {
		if d.references == 0 {
			return errors.New("onscreen renderer-data DEC reached ref0")
		}
		d.references--
		if d.references != 0 {
			return nil
		}
		d.retiring = true
	}
	if err := resumePrivateImageCall(&d.pending, d.native.releaseSourceOnscreenColor); err != nil {
		return &privateImageError{err, d.ReleaseCurrentBufferData}
	}
	d.retired = true
	return nil
}

func (r *sourceRendererFrameOwner) closeOnscreenColor() error {
	g := r.rootOnscreen
	if g == nil || g.retired {
		return nil
	}
	if err := r.currentOnscreenOwner(); err != nil {
		return err
	}
	g.closing = true
	if g.attachPending != nil {
		if err := resumePrivateImageCall(&g.attachPending, func() error { return g.buffer.SetRendererData(g.data) }); err != nil {
			return err
		}
		g.attached = true
	}
	g.retiring = true
	if g.bufferHeld {
		if !g.releaseStarted {
			references, err := g.buffer.ReferenceCount()
			if err != nil {
				return err
			}
			if references != 1 || g.data.references > 1 {
				return errors.New("onscreen buffer/data still has an external owner at Window teardown")
			}
			data, err := g.buffer.RendererData()
			if err != nil {
				return err
			}
			if g.attached && data != g.data && !g.data.retired {
				return errors.New("onscreen teardown lost its attached renderer-data owner")
			}
			g.releaseStarted = true
		}
		if err := resumePrivateImageCall(&g.bufferPending, g.buffer.Release); err != nil {
			return err
		}
		g.bufferHeld = false
	}

	if !g.data.retired {
		if g.data.references != 0 {
			return errors.New("onscreen renderer-data owner survived Buffer(0) retirement")
		}
		if err := resumePrivateImageCall(&g.data.pending, g.data.native.releaseSourceOnscreenColor); err != nil {
			return err
		}
		g.data.retired = true
	}
	g.ready, g.retired = false, true
	r.lastOnscreen = nil
	return nil
}

func (r *sourceRendererFrameOwner) onscreenRetirementPending() bool {
	return r != nil && r.rootOnscreen != nil && r.rootOnscreen.closing && !r.rootOnscreen.retired
}

var _ nap.Current2DBufferRendererData = (*sourceOnscreenBufferData)(nil)
