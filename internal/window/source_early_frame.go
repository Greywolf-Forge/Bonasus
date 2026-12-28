//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "errors"

type SourceFrameV2 struct {
	renderer      *sourceRendererFrameOwner
	land          *Land
	target        sourceViewportTarget
	consumer      *drawConsumer
	progress      DrawProgress
	initial, last sourceEarlyFrameState
	retired       bool
	lightPrefix   *currentLightFramePrefix
}

type sourceEarlyAcquire struct {
	land     *Land
	target   sourceViewportTarget
	consumer *drawConsumer
	progress DrawProgress
	nonce    int64
}

type sourceRendererEarlyNative interface {
	acquireSourceEarlyFrame(uint64, int64) (sourceEarlyFrameState, error)
	beginSourceRenderScopeForFrame(int64) (sourceRenderScopeResult, error)
}

func copySourceEarlyState(v sourceEarlyFrameState) sourceEarlyFrameState {
	v.chain = append([]sourceEarlyViewport(nil), v.chain...)
	return v
}

func sameSourceEarlyOwner(a, b sourceEarlyFrameState) bool {
	if a.window != b.window || a.consumer != b.consumer || a.id != b.id || a.nonce != b.nonce ||
		a.windowID != b.windowID || a.renderThread != b.renderThread || a.glContext != b.glContext ||
		a.device != b.device || a.driver != b.driver || a.acquireRecording != b.acquireRecording ||
		a.nativeWidth != b.nativeWidth || a.nativeHeight != b.nativeHeight || len(a.chain) != len(b.chain) {
		return false
	}
	for i := range a.chain {
		if a.chain[i] != b.chain[i] {
			return false
		}
	}
	return true
}

func sourceEarlyBackingCount(f sourceEarlyFrameState) int64 {
	ids := make(map[uint64]struct{}, len(f.chain)*4)
	for _, row := range f.chain {
		for _, id := range [...]uint64{row.linear, row.srgb, row.color, row.msaa} {
			if id != 0 {
				ids[id] = struct{}{}
			}
		}
	}
	return int64(len(ids))
}

func (r *sourceRendererFrameOwner) rememberEarlyError(err error) error {
	if err != nil && r.earlyFailure == nil {
		r.earlyFailure = err
	}
	return err
}

func (r *sourceRendererFrameOwner) acceptEarlyAcquisition(v sourceEarlyFrameState) error {
	p := r.earlyPending
	if p == nil || !v.known || !v.called || !v.callbackV2 || v.window != r.identity.window {
		return r.rememberEarlyError(errors.New("early acquisition has no exact reached Window observation"))
	}
	if !v.acquired {
		if v.id != 0 || v.nonce != 0 || v.consumer != 0 || len(v.chain) != 0 ||
			v.completed || v.contextMatches || v.released || v.releaseCalled || v.releaseError != 0 ||
			v.commandAttempted || v.commandToken != 0 || v.acquireRecording != 0 {
			return r.rememberEarlyError(errors.New("early no-acquisition result contains an owned prefix"))
		}
		r.earlyPending = nil
		return r.rememberEarlyError(errors.New("native early frame acquisition was refused"))
	}
	if err := v.validateAcquired(r.identity); err != nil {
		return r.rememberEarlyError(err)
	}
	if v.nonce != p.nonce || v.consumer != uint64(p.target.viewport) ||
		v.chain[0].target != uint64(p.target.target) || p.target.window != SourceWindowRID(v.window) {
		return r.rememberEarlyError(errors.New("early acquisition changed its requested Land leaf or nonce"))
	}
	r.early = &SourceFrameV2{renderer: r, land: p.land, target: p.target,
		consumer: p.consumer, progress: p.progress, initial: copySourceEarlyState(v), last: copySourceEarlyState(v)}
	r.earlyPending = nil
	if !v.completed || !v.contextMatches || v.released || v.releaseCalled || v.failure != 0 {
		return r.rememberEarlyError(errors.New("native acquired early frame returned an incomplete or failed prefix"))
	}
	return nil
}

func (r *sourceRendererFrameOwner) observeEarly(state sourceRenderWindowState) error {
	if r.early == nil && r.earlyPending == nil {
		return nil
	}
	n := state.normal
	if !state.known || state.identity != r.identity || !n.available || !n.known || n.version != 2 ||
		!n.early.known || !n.early.called || n.early.window != r.identity.window ||
		n.early.failure != n.failure || n.early.nonce != n.nonce || n.early.commandToken != n.token {
		return r.rememberEarlyError(errors.New("early frame observation is unknown or changed its native owner"))
	}
	var err error
	if r.earlyPending != nil {
		err = r.acceptEarlyAcquisition(n.early)
	}
	if f := r.early; f != nil {
		if e := n.early.validateAcquired(r.identity); e != nil {
			return errors.Join(err, r.rememberEarlyError(e))
		}
		if !sameSourceEarlyOwner(f.initial, n.early) {
			return errors.Join(err, r.rememberEarlyError(errors.New("early frame retained context or ancestry changed")))
		}
		if !r.earlyCommandMatches(n.early) {
			return errors.Join(err, r.rememberEarlyError(errors.New("early frame observation changed its command owner")))
		}
		f.last = copySourceEarlyState(n.early)
	}
	return errors.Join(err, r.rememberEarlyError(n.operationError()))
}

func (r *sourceRendererFrameOwner) earlyCommandMatches(v sourceEarlyFrameState) bool {
	f := r.frame
	if f == nil {
		return v.commandToken == 0
	}
	return f.normalEnclosing && f.earlyFrameID == v.id && f.earlyConsumer == v.consumer &&
		f.nonce == v.nonce && f.token == v.commandToken
}

func (r *sourceRendererFrameOwner) retireEarly(state sourceRenderWindowState) error {
	if r.early == nil && r.earlyPending == nil {
		return nil
	}
	observed := r.observeEarly(state)
	if r.earlyPending != nil {
		return errors.Join(observed, errors.New("early acquisition request still has an unknown native outcome"))
	}
	if f := r.early; f != nil && (!state.known || state.identity != r.identity ||
		!sameSourceEarlyOwner(f.initial, state.normal.early) || !r.earlyCommandMatches(state.normal.early)) {
		return errors.Join(observed, errors.New("early retirement has no exact retained owner"))
	}
	if err := state.normal.v2Retirement(state, r.window.normalCallbackAttempted); err != nil {
		return errors.Join(observed, err)
	}
	if f := r.early; f != nil {
		f.retired = true
		r.early = nil
		r.window.retireCurrentLightFrame(f)
	}
	return errors.Join(observed, r.earlyFailure)
}
