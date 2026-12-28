//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
)

type sourceNormalDisplay struct {
	token                                                        int64
	window                                                       uint64
	target                                                       uint64
	windowID                                                     int64
	backend, failure                                             int64
	blit, submitted, fenceSubmitted, swapCalled, presentAccepted bool
	previousPresent, suboptimal                                  bool
}

type sourceNormalState struct {
	version, beginError                                      int64
	beginCalled, beginReturned, beginErrorKnown              bool
	cleanupAfterFrameEnd, cleanupGLCalled, cleanupGLReturned bool
	early                                                    sourceEarlyFrameState
	terminalCalled, terminalReturned, terminalDrained        bool
	terminalError                                            int64
	available, known, registered, active                     bool
	phase, failure                                           int64
	callbackCalled, callbackReturned, callbackErrorKnown     bool
	callbackError                                            int64
	token, nonce                                             int64
	physicalReleased                                         bool
	window, renderTarget, texture                            uint64
	windowID, renderThread, glContext, recordingSerial       int64
	ordinaryEntered, ordinaryReturned                        bool
	endCalled, endReturned, endErrorKnown                    bool
	endError                                                 int64
	frameEndCalled, frameEndReturned                         bool
	cleanupPending, cleanupCalled, cleanupReturned           bool
	cleanupError                                             int64
	recordingBefore, recordingAfter                          sourceRenderRDState
	displayKnown                                             bool
	display                                                  sourceNormalDisplay
}

func (n sourceNormalState) matches(r *sourceRendererFrameOwner) bool {
	return n.known && n.window == r.identity.window &&
		n.renderTarget == r.identity.renderTarget && n.texture == r.identity.texture &&
		n.windowID == r.identity.windowID && n.renderThread == r.identity.renderThread &&
		n.glContext == r.identity.glContext
}

func (n sourceNormalState) operationError() error {
	if n.known && n.failure != 0 {
		return fmt.Errorf("native normal frame refused phase %d with Error %d", n.phase, n.failure)
	}
	return nil
}

func (n sourceNormalState) hasTerminalAttempt() bool {
	return n.terminalCalled || n.terminalReturned || n.terminalDrained || n.terminalError != 0
}

func (n sourceNormalState) terminalCompleted(state sourceRenderWindowState) bool {
	d := state.rd
	return state.known && state.identity.backend == "rd" && n.known && n.failure != 0 &&
		n.terminalCalled && n.terminalReturned && n.terminalError == 0 && n.terminalDrained &&
		!n.active && !n.cleanupPending && (!n.cleanupCalled || n.cleanupReturned) &&
		(n.token == 0 || n.physicalReleased) && !state.physicalScopeActive &&
		state.selectedGroup == 0 && state.selectedImage == 0 && state.selectedRenderTarget == 0 &&
		d.device != 0 && d.driver != 0 && d.frameSubmissionFailed && d.rejectedFrameDrained &&
		!d.recordingOpen && d.activeToken == 0 && d.pinnedResources == 0 &&
		!d.drawList && !d.computeList && !d.raytracingList && !d.colorPermit && !d.geometryPermit
}

func (r *sourceRendererFrameOwner) releaseNormalPhysical() (bool, error) {
	if err := r.current(); err != nil {
		return false, err
	}
	f := r.frame
	if f == nil || !f.normalEnclosing {
		return false, errors.New("normal physical release has no matching enclosing")
	}
	var err error
	if f.token == 0 || !f.last.known {
		err = r.resolveScope()
	}
	if f.token <= 0 || !f.last.known {
		return false, errors.Join(err, errors.New("normal physical token remains unresolved"))
	}
	if f.last.closed && f.last.endCompleted {
		return true, err
	}
	if r.groupActive || !r.groupKnown || r.normal7 != nil || f.endSlot != nil {
		return false, errors.Join(err, errors.New("normal physical release retains a group or SOURCE end"))
	}
	v, callErr := r.native.endSourceRenderScope(f.token)
	err = errors.Join(err, callErr, r.acceptScope(v))
	if !f.last.known || !f.last.closed || !f.last.endCompleted {
		return false, errors.Join(err, errors.New("normal physical release remains incomplete"))
	}
	return true, err
}

func (r *sourceRendererFrameOwner) validateNormalEnd(n sourceNormalState) error {
	if err := r.current(); err != nil {
		return err
	}
	f := r.frame
	if f == nil || !f.normalEnclosing || !f.last.known ||
		!f.last.closed || !f.last.endCompleted || f.endStored ||
		r.normalState != sourceRendererInside || r.offscreenState != 0 ||
		r.groupActive || !r.groupKnown {
		return errors.New("normal END lacks its released physical prefix and SOURCE enum1")
	}
	if !n.matches(r) || !n.active || n.phase != 2 || n.failure != 0 ||
		n.token != f.token || n.nonce != f.nonce || !n.physicalReleased ||
		!n.callbackCalled || !n.callbackReturned || !n.callbackErrorKnown || n.callbackError != 0 ||
		!n.ordinaryEntered || !n.ordinaryReturned || !n.endCalled || n.endReturned {
		return errors.New("normal END was not reached after the exact ordinary viewport draw")
	}
	return r.validateEarlyEnd(n)
}

func (r *sourceRendererFrameOwner) finishNormalEnd(n sourceNormalState) error {
	return r.finishNormalEndWithCheck(n, nil)
}

func (r *sourceRendererFrameOwner) finishNormalEndWithCheck(n sourceNormalState, check func() error) error {
	if err := r.validateNormalEnd(n); err != nil {
		return err
	}
	f := r.frame
	if f.normalEndCheckCalled {
		return errors.New("SOURCE normal END check was already consumed")
	}
	if check != nil {
		f.normalEndCheckCalled = true
		if err := check(); err != nil {
			return err
		}
		if r.frame != f {
			return errors.New("SOURCE normal END check changed its frame owner")
		}
		if err := r.current(); err != nil {
			return err
		}
		if r.window.drawFailure != nil {
			return r.window.drawFailure
		}

		state, err := r.native.observeSourceRenderWindow()
		if err != nil {
			return err
		}
		if r.frame != f || !state.known || state.identity != r.identity ||
			state.physicalScopeActive || state.selectedGroup != 0 ||
			state.selectedImage != 0 || state.selectedRenderTarget != 0 ||
			!state.lastClosed.known || !state.lastClosed.closed || !state.lastClosed.endCompleted ||
			state.lastClosed.token != f.token || state.lastClosed.nonce != f.nonce {
			return errors.New("SOURCE normal END check lost its actual closed scope")
		}
		if r.window.drawFailure != nil {
			return r.window.drawFailure
		}
		if err := r.validateNormalEnd(state.normal); err != nil {
			return err
		}
	}
	r.resetCurrentAfterEnd()
	f.endSlot, f.endValue, f.endStored = &r.normalState, sourceRendererWaitingForDisplay, true
	r.normalState = sourceRendererWaitingForDisplay
	return r.drainHolds()
}

func (r *sourceRendererFrameOwner) acceptNormalDisplay(n sourceNormalState) error {
	if err := r.current(); err != nil {
		return err
	}
	f := r.frame
	if f == nil || !f.normalEnclosing || !f.endStored ||
		r.normalState != sourceRendererWaitingForDisplay || r.offscreenState != 0 ||
		!f.last.known || !f.last.closed || !f.last.endCompleted {
		return errors.New("normal Display lacks the exact completed SOURCE end")
	}
	if !n.matches(r) || n.active || n.phase != 2 || n.failure != 0 ||
		n.token != f.token || n.nonce != f.nonce || !n.physicalReleased ||
		!n.callbackCalled || !n.callbackReturned || !n.callbackErrorKnown || n.callbackError != 0 ||
		!n.ordinaryEntered || !n.ordinaryReturned ||
		!n.endCalled || !n.endReturned || !n.endErrorKnown || n.endError != 0 ||
		!n.frameEndCalled || !n.frameEndReturned || n.cleanupPending || n.cleanupCalled || n.hasTerminalAttempt() ||
		!n.displayKnown {
		return errors.New("normal Display has no complete matching native observation")
	}
	d := n.display
	if d.token != f.token || d.window != r.identity.window ||
		d.target != r.identity.renderTarget || d.windowID != r.identity.windowID ||
		d.failure != 0 || !d.blit || !d.presentAccepted {
		return errors.New("normal Display has no accepted presentation of this Window/token")
	}
	switch r.identity.backend {
	case "gl_compatibility":

		if d.backend != sourceGLSwapBackend || !d.swapCalled {
			return errors.New("normal Display requires a successful native GL swap result")
		}
	case "rd":

		if d.backend != sourceVulkanBackend || !d.submitted || !d.fenceSubmitted ||
			n.recordingSerial <= 0 || n.recordingSerial != f.last.rd.recordingSerial {
			return errors.New("normal Display has no matching Vulkan submission/presentation")
		}
	default:
		return errors.New("normal Display backend is unavailable")
	}
	r.normalDisplays++
	r.normalState = sourceRendererOutside
	r.frame = nil
	return nil
}

func (w *Window) observeSourceNormalIteration() error {
	if !w.normalCallbackAttempted {
		return nil
	}
	r, err := w.currentSourceRendererFrame()
	if err != nil {
		return err
	}
	state, readErr := r.native.observeSourceRenderWindow()
	n := state.normal
	if !n.available || !n.known {
		return errors.Join(readErr, errors.New("normal enclosing observation is unavailable"))
	}
	err = errors.Join(readErr, n.operationError(), r.observeEarly(state))
	if r.frame == nil {
		if n.active || n.cleanupPending {
			r.unboundNative = true
			return errors.Join(err, errors.New("native normal enclosing retains an unbound prefix"))
		}
		return err
	}
	if !r.frame.normalEnclosing {
		return errors.Join(err, errors.New("normal callback encountered another SOURCE frame"))
	}
	if w.normalCallbackV2 {
		e := r.retireEarly(state)
		err = errors.Join(err, e)
		if e != nil || r.early != nil || r.earlyPending != nil {
			return err
		}
	}
	if e := r.acceptNormalDisplay(n); e != nil {
		err = errors.Join(err, e)
	}
	return err
}

func (w *Window) retireSourceNormalEnclosing(r *sourceRendererFrameOwner) (bool, error) {
	if !w.normalCallbackAttempted {
		if r.early != nil || r.earlyPending != nil {
			return false, errors.New("early native frame lost its registered callback owner")
		}
		return true, nil
	}
	var err error
	if f := r.frame; f != nil && f.normalEnclosing && f.token == 0 {
		err = errors.Join(err, r.resolveScope())
	}
	if f := r.frame; f != nil && f.normalEnclosing && f.token > 0 {
		closed, e := r.releaseNormalPhysical()
		err = errors.Join(err, e)
		if !closed {
			return false, err
		}
	}
	state, readErr := r.native.observeSourceRenderWindow()
	err = errors.Join(err, readErr)
	n := state.normal
	err = errors.Join(err, n.operationError(), r.observeEarly(state), r.earlyFailure)
	if !state.known || state.identity != r.identity || state.physicalScopeActive ||
		state.selectedGroup != 0 || !n.available || !n.known {
		r.unboundNative = true
		return false, errors.Join(err, errors.New("normal cleanup cannot prove its actual physical owner"))
	}
	if n.active || n.cleanupPending {

		terminalAvailable := state.identity.backend == "rd" && state.rd.frameSubmissionFailed && !n.terminalCalled
		if !n.matches(r) || !n.cleanupPending || n.terminalCalled || (n.cleanupCalled && !terminalAvailable) {
			r.unboundNative = true
			return false, errors.Join(err, errors.New("normal cleanup is absent, consumed or belongs to another Window"))
		}
		if f := r.frame; f != nil {
			if !f.normalEnclosing ||
				(n.token != 0 && (n.token != f.token || n.nonce != f.nonce ||
					!f.last.known || !f.last.closed || !f.last.endCompleted)) ||
				(n.token == 0 && (f.beginStored || r.normalState != sourceRendererOutside)) {
				r.unboundNative = true
				return false, errors.Join(err, errors.New("normal cleanup changed its acquisition prefix"))
			}
		} else if n.token != 0 {
			r.unboundNative = true
			return false, errors.Join(err, errors.New("normal cleanup lost its acquired token owner"))
		}
		if early := r.early; early != nil && !sameSourceEarlyOwner(early.initial, n.early) {
			return false, errors.Join(err, errors.New("normal cleanup changed its retained early owner"))
		}
		if r.earlyPending != nil {
			return false, errors.Join(err, errors.New("normal cleanup cannot discard an unknown early acquisition"))
		}
		err = errors.Join(err, w.cleanupSourceNormalFrame())
		state, readErr = r.native.observeSourceRenderWindow()
		err = errors.Join(err, readErr)
		n = state.normal
	}
	if n.cleanupCalled && n.cleanupError != 0 {
		err = errors.Join(err, fmt.Errorf("native normal cleanup returned Error %d", n.cleanupError))
	}
	if n.terminalCalled && n.terminalError != 0 {
		err = errors.Join(err, fmt.Errorf("native rejected-frame drain returned Error %d", n.terminalError))
	}
	terminalCompleted := n.matches(r) && n.terminalCompleted(state)
	v2Err := n.v2Retirement(state, w.normalCallbackAttempted)
	err = errors.Join(err, v2Err)
	if v2Err != nil || !state.known || state.identity != r.identity || state.physicalScopeActive ||
		state.selectedGroup != 0 || !n.known || n.active || n.cleanupPending ||
		(n.hasTerminalAttempt() && !terminalCompleted) ||
		(n.cleanupCalled && (!n.cleanupReturned || n.cleanupError != 0) && !terminalCompleted) {
		r.unboundNative = true
		return false, errors.Join(err, errors.New("normal cleanup retains a physical enclosing"))
	}
	err = errors.Join(err, r.retireEarly(state))
	if r.early != nil || r.earlyPending != nil {
		return false, errors.Join(err, errors.New("normal cleanup retains its early native frame"))
	}
	if f := r.frame; f != nil && f.normalEnclosing {
		if f.token != 0 && (!f.last.known || !f.last.closed || !f.last.endCompleted) {
			r.unboundNative = true
			return false, errors.Join(err, errors.New("normal cleanup has no accepted physical end"))
		}
		r.frame = nil
	}
	r.unboundNative = false
	return true, err
}
