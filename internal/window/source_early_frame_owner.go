//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"math"
)

func (r *sourceRendererFrameOwner) earlyCallbackContext(progress DrawProgress, state sourceRenderWindowState, phase int64) error {
	if err := r.current(); err != nil {
		return err
	}
	w, n := r.window, state.normal
	if !w.normalCallbackV2 || !w.normalCallbackAttempted || !w.drawRunning ||
		w.drawConsumer == nil || w.drawConsumer.earlyBegin == nil || w.drawConsumer.source == nil || w.drawConsumer.endCheck == nil ||
		w.drawFrame != progress || progress.Begun == 0 || progress.Completed == math.MaxUint64 ||
		progress.Begun != progress.Completed+1 || w.drawFailure != nil {
		return errors.Join(w.drawFailure, errors.New("early frame requires the same actual V2 callback and DrawProgress"))
	}
	if !state.known || state.identity != r.identity || !n.available || n.version != 2 ||
		!n.matches(r) || !n.registered || !n.active || n.phase != phase || n.failure != 0 ||
		!n.beginCalled || (phase == 0 && n.beginReturned) ||
		(phase != 0 && (!n.beginReturned || !n.beginErrorKnown || n.beginError != 0)) {
		return errors.New("early frame did not reach its exact native BEGIN or DRAW frontier")
	}
	return nil
}

func (l *Land) AcquireSourceFrameV2(progress DrawProgress) (*SourceFrameV2, error) {
	if l == nil || l.window == nil || l.root == nil || l.units == nil || l.units.port == nil {
		return nil, errors.New("early SOURCE frame requires the actual ordinary WORLD viewport leaf")
	}
	w := l.window
	if err := w.check(); err != nil {
		return nil, err
	}
	r, err := w.currentSourceRendererFrame()
	if err != nil {
		return nil, err
	}
	state, err := r.native.observeSourceRenderWindow()
	if err != nil {
		return nil, r.rememberEarlyError(err)
	}
	if err = r.earlyCallbackContext(progress, state, 0); err != nil {
		return nil, r.rememberEarlyError(err)
	}
	viewport, target, err := w.sourceViewportTarget(l.units.port)
	if err != nil {
		return nil, r.rememberEarlyError(err)
	}
	actual := sourceViewportTarget{window: SourceWindowRID(r.identity.window), viewport: viewport, target: target}
	if !actual.child() {
		return nil, r.rememberEarlyError(errors.New("early SOURCE frame has no same-Window child target"))
	}
	frame, err := r.acquireEarly(l, actual, progress, state)
	if err == nil {
		err = r.rememberEarlyError(w.beginCurrentLightFrame(frame))
	}
	return frame, err
}

func (r *sourceRendererFrameOwner) acquireEarly(l *Land, target sourceViewportTarget, progress DrawProgress, state sourceRenderWindowState) (*SourceFrameV2, error) {
	if err := r.earlyCallbackContext(progress, state, 0); err != nil {
		return nil, r.rememberEarlyError(err)
	}
	n := state.normal
	if r.early != nil || r.earlyPending != nil || r.earlyFailure != nil || r.frame != nil ||
		r.entered() || r.offscreenState != 0 || r.normalState != sourceRendererOutside ||
		r.groupActive || !r.groupKnown || r.initializer != nil || r.normal7 != nil || r.unframed != nil || r.unboundNative ||
		len(r.retiringHolds) != 0 || state.physicalScopeActive || state.selectedGroup != 0 ||
		state.selectedImage != 0 || state.selectedRenderTarget != 0 || !n.early.known ||
		n.early.acquired || n.early.id != 0 || n.early.nonce != 0 || n.early.consumer != 0 ||
		n.early.released || n.early.releaseCalled || len(n.early.chain) != 0 ||
		!n.early.called || !n.early.callbackV2 || n.early.window != r.identity.window ||
		n.early.completed || n.early.contextMatches || n.early.failure != 0 || n.early.releaseError != 0 ||
		n.early.commandAttempted || n.early.commandToken != 0 || n.early.acquireRecording != 0 ||
		target.window != SourceWindowRID(r.identity.window) || !target.child() || l == nil || l.window != r.window {
		return nil, r.rememberEarlyError(errors.New("early acquisition cannot replace an existing or unresolved native prefix"))
	}
	if r.identity.backend == "rd" && (!state.rd.frameHoldKnown || state.rd.frameHoldToken != 0 ||
		state.rd.frameHoldPins != 0 || state.rd.commandFrameHold != 0 || state.rd.frameHoldMatches ||
		!sourceEarlyNoCommands(state.rd) || !state.rd.recordingOpen || state.rd.recordingSerial <= 0 ||
		state.rd.frameSubmissionFailed) {
		return nil, r.rememberEarlyError(errors.New("early acquisition requires the actual empty RD command and frame prefixes"))
	}
	native, ok := r.native.(sourceRendererEarlyNative)
	if !ok {
		return nil, r.rememberEarlyError(errors.New("native early frame V2 receiver is unavailable"))
	}

	if state.lastClosed.known && state.lastClosed.identity == r.identity && state.lastClosed.nonce > r.nextNonce {
		r.nextNonce = state.lastClosed.nonce
	}
	if r.nextNonce >= math.MaxInt64 {
		return nil, r.rememberEarlyError(errors.New("native scope request nonce exhausted"))
	}
	r.nextNonce++
	r.earlyPending = &sourceEarlyAcquire{land: l, target: target, consumer: r.window.drawConsumer,
		progress: progress, nonce: r.nextNonce}
	value, callErr := native.acquireSourceEarlyFrame(uint64(target.viewport), r.nextNonce)
	r.rememberEarlyError(callErr)
	if !value.called && !value.known && !value.acquired {
		r.earlyPending = nil
		return nil, r.rememberEarlyError(errors.Join(callErr, errors.New("native early acquire call was not reached")))
	}
	err := errors.Join(callErr, r.acceptEarlyAcquisition(value))

	observed, readErr := r.native.observeSourceRenderWindow()
	r.rememberEarlyError(readErr)
	err = errors.Join(err, readErr, r.observeEarly(observed))
	if err == nil {
		err = r.validateEarlyAt(l, r.early, observed, 0)
	}
	r.rememberEarlyError(err)
	return r.early, err
}

func (r *sourceRendererFrameOwner) validateEarlyAt(l *Land, frame *SourceFrameV2, state sourceRenderWindowState, phase int64) error {
	if frame == nil || frame != r.early || frame.renderer != r || frame.land != l || frame.retired ||
		r.earlyPending != nil || frame.consumer != r.window.drawConsumer || frame.progress != r.window.drawFrame {
		return errors.New("early publication changed its actual frame, Land or callback consumer")
	}
	if err := r.earlyCallbackContext(frame.progress, state, phase); err != nil {
		return err
	}
	if err := r.observeEarly(state); err != nil {
		return err
	}
	if r.earlyFailure != nil {
		return r.earlyFailure
	}
	f := frame.last
	if !f.completed || !f.contextMatches || !f.acquired || f.released || f.releaseCalled ||
		f.releaseError != 0 || f.failure != 0 || state.physicalScopeActive || state.selectedGroup != 0 ||
		state.selectedImage != 0 || state.selectedRenderTarget != 0 || r.frame != nil ||
		r.entered() || r.normalState != sourceRendererOutside || r.offscreenState != 0 ||
		r.groupActive || !r.groupKnown || r.initializer != nil || r.normal7 != nil || r.unframed != nil {
		return errors.New("early publication is outside the held pre-command native frontier")
	}
	if r.identity.backend == "rd" {
		d := state.rd
		if !d.frameHoldKnown || d.device != f.device || d.driver != f.driver ||
			d.frameHoldToken != f.id || d.frameHoldPins != sourceEarlyBackingCount(f) || !d.frameHoldMatches ||
			d.commandFrameHold != 0 || !sourceEarlyNoCommands(d) || !d.recordingOpen ||
			d.recordingSerial <= 0 || d.frameSubmissionFailed ||
			(phase == 1 && d.recordingSerial != state.normal.recordingSerial) {
			return errors.New("early publication lost its actual frame hold or current RD recording")
		}
	}
	return nil
}

func (r *sourceRendererFrameOwner) prepareEarlyRegistration() error {
	if err := r.current(); err != nil {
		return err
	}
	state, err := r.native.observeSourceRenderWindow()
	if err != nil || !state.known || state.identity != r.identity || r.busy() ||
		state.physicalScopeActive || state.selectedGroup != 0 || state.normal.active || state.normal.cleanupPending {
		return errors.Join(err, errors.New("V2 callback registration has no idle actual Window owner"))
	}
	if err := state.normal.v2Retirement(state, r.window.normalCallbackAttempted); err != nil {
		return err
	}
	if err := state.normal.operationError(); err != nil {
		return err
	}

	if state.normal.early.known && state.normal.early.window == r.identity.window &&
		state.normal.early.nonce > r.nextNonce {
		r.nextNonce = state.normal.early.nonce
	}
	if state.lastClosed.known && state.lastClosed.identity == r.identity &&
		state.lastClosed.nonce > r.nextNonce {
		r.nextNonce = state.lastClosed.nonce
	}
	return nil
}

func (l *Land) checkSourceEarlyTeardown() error {
	if r := l.window.sourceRendererFrameBinding; r != nil &&
		((r.early != nil && r.early.land == l) || (r.earlyPending != nil && r.earlyPending.land == l)) {
		return errors.New("Land teardown retains its acquired or unresolved early SOURCE frame")
	}
	return nil
}
