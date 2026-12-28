//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "errors"

func (r *sourceRendererFrameOwner) checkExtentOwner(expected sourceRenderIdentity) error {
	if err := r.current(); err != nil {
		return err
	}
	w := r.window
	if r.busy() || w.drawRunning || w.nativeIterating || w.nativeCallDepth != 0 || w.nativeDraining ||
		w.privateSceneAlpha.frame != nil || w.privateSceneScope != nil {
		return errors.New("window resize reached an active renderer")
	}
	state, err := r.native.observeSourceRenderWindow()
	if err != nil {
		return err
	}
	if !state.backendReady {
		return errors.New("window resize lost its rendering backend")
	}
	return errors.Join(r.current(), state.checkIdleOwner(expected, w.normalCallbackAttempted))
}

func (r *sourceRendererFrameOwner) beforeExtentChange() error {
	if err := r.checkExtentOwner(r.identity); err != nil {
		return err
	}
	buffer, err := r.borrowOnscreenColor()
	if err != nil {
		return err
	}
	count, err := buffer.ReferenceCount()
	if err != nil {
		return err
	}
	g := r.rootOnscreen
	if count != 1 || g.data.references != 1 {
		return errors.New("window resize requires exclusive ownership of the onscreen buffer and data")
	}
	if g.identity.width != r.identity.width || g.identity.height != r.identity.height || g.identity.viewport != r.identity.window {
		return errors.New("window and onscreen buffer have different roots or dimensions")
	}
	return nil
}

func (r *sourceRendererFrameOwner) finishExtentChange(width, height uint32) error {
	frame := r.identity
	frame.width, frame.height = width, height
	if err := r.checkExtentOwner(frame); err != nil {
		return err
	}
	g := r.rootOnscreen
	want := g.identity
	want.width, want.height = width, height
	got, err := g.data.native.observeSourceOnscreenColor()
	if err != nil || got != want || g != r.rootOnscreen || g != r.lastOnscreen {
		g.invalid = errors.Join(err, errors.New("window resize changed the onscreen owner or did not reach the requested extent"))
		return g.invalid
	}
	if err = r.current(); err != nil {
		return err
	}
	if frame == r.identity {
		return nil
	}

	r.identity = frame
	if err = r.closeOnscreenColor(); err != nil {
		return err
	}
	lease, root, err := r.window.acquireSourceOnscreenColor()
	if root != want {
		err = errors.Join(err, errors.New("window resize reacquired a different native texture"))
	}
	return r.bindOnscreenColor(lease, root, err)
}
