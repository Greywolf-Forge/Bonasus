//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "errors"

func (r *sourceRendererFrameOwner) beginEarlyNormal() (sourceNativeOutcome, error) {
	result := sourceNativeOutcome{known: true}
	frame := r.early
	if frame == nil {
		return result, r.rememberEarlyError(errors.New("V2 DRAW has no acquired early frame"))
	}
	state, err := r.native.observeSourceRenderWindow()
	if err == nil {
		err = r.validateEarlyAt(frame.land, frame, state, 1)
	}
	if err != nil {
		return result, r.rememberEarlyError(err)
	}
	native, ok := r.native.(sourceRendererEarlyNative)
	if !ok {
		return result, r.rememberEarlyError(errors.New("V2 late scope receiver is unavailable"))
	}
	f := &sourceRendererNativeFrame{nonce: frame.initial.nonce, beginSlot: &r.normalState,
		normalEnclosing: true, earlyFrameID: frame.initial.id, earlyConsumer: frame.initial.consumer}
	r.frame = f
	result.called, result.known = true, false
	value, callErr := native.beginSourceRenderScopeForFrame(frame.initial.id)
	r.rememberEarlyError(callErr)
	if accepted := r.acceptScope(value); accepted != nil {
		return result, r.rememberEarlyError(errors.Join(callErr, accepted))
	}
	result.known, result.completed = true, value.beginCompleted
	err = callErr
	if !value.completed || !result.completed {
		err = errors.Join(err, errors.New("V2 late command admission did not complete"))
	}
	if value.token == 0 {
		r.frame = nil
	} else if r.identity.backend == "rd" {
		d, actual := value.rd, state.rd
		if !d.frameHoldKnown || !d.frameHoldMatches || d.frameHoldToken != frame.initial.id ||
			d.frameHoldPins != sourceEarlyBackingCount(frame.initial) || d.commandFrameHold != frame.initial.id ||
			d.device != actual.device || d.driver != actual.driver ||
			d.recordingSerial != actual.recordingSerial || d.frameSlot != actual.frameSlot ||
			d.framesDrawn != actual.framesDrawn || d.commandBuffer != actual.commandBuffer {
			err = errors.Join(err, errors.New("V2 late command scope changed the held frame or post-update recording"))
		}
	}
	err = errors.Join(err, r.current())
	return result, r.rememberEarlyError(err)
}

func (r *sourceRendererFrameOwner) validateEarlyEnd(n sourceNormalState) error {
	if !r.window.normalCallbackV2 {
		return nil
	}
	early, f := r.early, r.frame
	if early == nil || f == nil || r.earlyPending != nil || early.retired ||
		r.earlyFailure != nil || early.consumer != r.window.drawConsumer ||
		early.progress != r.window.drawFrame || f.earlyFrameID != early.initial.id ||
		f.earlyConsumer != early.initial.consumer || f.nonce != early.initial.nonce ||
		n.version != 2 || !n.beginCalled || !n.beginReturned || !n.beginErrorKnown || n.beginError != 0 ||
		!n.early.acquired || n.early.released || n.early.releaseCalled ||
		!n.early.completed || !n.early.contextMatches || n.early.failure != 0 ||
		n.early.releaseError != 0 || !n.early.commandAttempted || n.early.commandToken != f.token ||
		!sameSourceEarlyOwner(early.initial, n.early) {
		return errors.Join(r.earlyFailure, errors.New("V2 END lost its same early frame, consumer or held native prefix"))
	}
	return n.early.validateAcquired(r.identity)
}

func (l *Land) checkSourceEarlyBegin(frame *SourceFrameV2) error {
	if l == nil || l.window == nil || frame == nil || frame.renderer == nil {
		return errors.New("Water V2 publication has no actual early frame")
	}
	r := frame.renderer
	if r.window != l.window {
		return errors.New("Water V2 publication belongs to another Window")
	}
	state, err := r.native.observeSourceRenderWindow()
	if err == nil {
		err = r.validateEarlyAt(l, frame, state, 0)
	}
	return r.rememberEarlyError(err)
}

func (l *Land) checkSourceEarlyDraw(frame *SourceFrameV2) error {
	return l.checkSourceEarlyCommand(frame, false)
}

func (l *Land) checkSourceEarlyCommand(frame *SourceFrameV2, end bool) error {
	if frame == nil {
		return nil
	}
	if l == nil || l.window == nil || frame.renderer == nil {
		return errors.New("Water V2 DRAW has no actual Land owner")
	}
	r := frame.renderer
	f := r.frame
	if r.window != l.window || frame != r.early || frame.land != l || frame.retired ||
		r.earlyPending != nil || r.earlyFailure != nil ||
		frame.consumer != r.window.drawConsumer || frame.progress != r.window.drawFrame ||
		!r.window.drawRunning || !r.window.normalCallbackV2 ||
		f == nil || !f.normalEnclosing || !f.beginStored || f.endStored ||
		f.last.active == end || f.last.closed != end || f.normalEndCheckCalled != end ||
		f.earlyFrameID != frame.initial.id || f.earlyConsumer != frame.initial.consumer ||
		f.nonce != frame.initial.nonce {
		return errors.Join(r.earlyFailure, errors.New("Water V2 DRAW changed its early frame or late command scope"))
	}
	return r.current()
}
