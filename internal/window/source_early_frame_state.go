//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "errors"

type sourceEarlyViewport struct {
	viewport, parent, target, texture    uint64
	linear, srgb, color, msaa, glTexture uint64
	windowID                             int64
	width, height                        int32
}

type sourceEarlyFrameState struct {
	sourceNativeOutcome
	contextMatches, acquired, released, releaseCalled          bool
	callbackV2, commandAttempted                               bool
	window, consumer                                           uint64
	id, nonce, releaseError, acquireRecording, commandToken    int64
	windowID, renderThread, glContext, device, driver, failure int64
	nativeWidth, nativeHeight                                  int32
	chain                                                      []sourceEarlyViewport
}

func (f sourceEarlyFrameState) validateAcquired(id sourceRenderIdentity) error {
	if !f.called || !f.known || !f.callbackV2 || !f.acquired ||
		f.window != id.window || f.consumer == 0 ||
		f.id <= 0 || f.nonce <= 0 || f.windowID != id.windowID ||
		f.renderThread != id.renderThread || f.glContext != id.glContext ||
		f.nativeWidth <= 0 || f.nativeHeight <= 0 || len(f.chain) == 0 {
		return errors.New("V2 frame has no complete same-Window acquisition identity")
	}
	if f.chain[0].viewport != f.consumer {
		return errors.New("V2 retained chain does not start at its actual consumer")
	}
	seen := make(map[uint64]bool, len(f.chain))
	for i, row := range f.chain {
		if row.viewport == 0 || row.target == 0 || row.texture == 0 ||
			row.width <= 0 || row.height <= 0 || seen[row.viewport] {
			return errors.New("V2 retained chain has an invalid or repeated actual viewport")
		}
		seen[row.viewport] = true
		if i+1 < len(f.chain) {
			if row.parent != f.chain[i+1].viewport || row.windowID != -1 || row.viewport == f.window {
				return errors.New("V2 retained chain crosses a disconnected or foreign Window")
			}
		} else if row.viewport != f.window || row.windowID != id.windowID ||
			row.target != id.renderTarget || row.texture != id.texture {
			return errors.New("V2 retained chain does not end at its actual Window target")
		}
		switch id.backend {
		case "rd":
			if row.linear == 0 || row.srgb == 0 || row.color == 0 || row.glTexture != 0 {
				return errors.New("V2 retained RD viewport lacks actual backing identities")
			}
		case "gl_compatibility":
			if row.glTexture == 0 || row.linear != 0 || row.srgb != 0 || row.color != 0 || row.msaa != 0 {
				return errors.New("V2 retained GL viewport lacks its actual native texture")
			}
		default:
			return errors.New("V2 frame backend is unavailable")
		}
	}
	if id.backend == "rd" {
		if f.device == 0 || f.driver == 0 || f.acquireRecording <= 0 {
			return errors.New("V2 acquisition has no actual RD owner and recording")
		}
	} else if f.device != 0 || f.driver != 0 || f.acquireRecording != 0 {
		return errors.New("V2 GL acquisition contains a foreign RD owner")
	}
	return nil
}

func sourceEarlyNoCommands(d sourceRenderRDState) bool {
	return d.activeToken == 0 && d.pinnedResources == 0 &&
		!d.drawList && !d.computeList && !d.raytracingList && !d.colorPermit && !d.geometryPermit
}

func (n sourceNormalState) v2Retirement(state sourceRenderWindowState, callbackOwned bool) error {
	if n.version != 2 {
		return nil
	}
	f := n.early
	if !state.known || !n.available || !n.known || !f.called || !f.known ||
		!f.callbackV2 || f.window != state.identity.window || n.window != f.window ||
		f.failure != n.failure || f.nonce != n.nonce || f.commandToken != n.token ||
		n.active || n.cleanupPending || (n.registered && !callbackOwned) ||
		state.physicalScopeActive || state.selectedGroup != 0 ||
		state.selectedImage != 0 || state.selectedRenderTarget != 0 {
		return errors.New("V2 normal observation retains an active, unknown or foreign owner")
	}
	if state.identity.backend == "rd" && (!state.rd.frameHoldKnown || !sourceEarlyNoCommands(state.rd) ||
		state.rd.frameHoldToken != 0 || state.rd.frameHoldPins != 0 ||
		state.rd.commandFrameHold != 0 || state.rd.frameHoldMatches) {
		return errors.New("V2 terminal RD state still owns command or frame resources")
	}
	if !f.acquired {
		if f.id != 0 || f.nonce != 0 || f.consumer != 0 || len(f.chain) != 0 ||
			f.completed || f.contextMatches || f.released || f.releaseCalled || f.releaseError != 0 ||
			f.commandAttempted || f.commandToken != 0 || f.acquireRecording != 0 || n.token != 0 {
			return errors.New("V2 non-acquisition contains a reached ownership prefix")
		}
		return nil
	}
	if err := f.validateAcquired(state.identity); err != nil {
		return err
	}
	if f.completed || f.contextMatches || !f.released || !f.releaseCalled || f.releaseError != 0 ||
		f.failure != n.failure || f.nonce != n.nonce || f.commandToken != n.token ||
		(n.token > 0 && (!f.commandAttempted || !n.physicalReleased)) ||
		n.renderTarget != state.identity.renderTarget || n.texture != state.identity.texture ||
		n.windowID != f.windowID || n.renderThread != f.renderThread || n.glContext != f.glContext {
		return errors.New("V2 frame has no exact completed native hold release")
	}
	if state.identity.backend == "rd" {
		d := state.rd
		if d.device != f.device || d.driver != f.driver || !sourceEarlyNoCommands(d) ||
			d.frameHoldToken != 0 || d.frameHoldPins != 0 || d.commandFrameHold != 0 || d.frameHoldMatches {
			return errors.New("V2 terminal RD state still owns command or frame resources")
		}
	}
	if n.hasTerminalAttempt() {
		if !n.terminalCompleted(state) {
			return errors.New("V2 rejected frame has no completed actual terminal drain")
		}
		return nil
	}
	if n.cleanupCalled {
		if n.failure == 0 || !n.cleanupReturned || n.cleanupError != 0 ||
			(n.cleanupAfterFrameEnd && (!n.frameEndCalled || !n.frameEndReturned)) {
			return errors.New("V2 cleanup has no complete release-only terminal evidence")
		}
		if state.identity.backend == "rd" {
			before, after := n.recordingBefore, n.recordingAfter
			floor := before.recordingSerial
			if n.cleanupAfterFrameEnd {
				floor = n.recordingSerial
			}
			if !before.frameHoldKnown || !after.frameHoldKnown || before.device != f.device || before.driver != f.driver ||
				after.device != f.device || after.driver != f.driver || floor <= 0 ||
				after.recordingSerial <= floor || !after.recordingOpen || after.frameSubmissionFailed ||
				!sourceEarlyNoCommands(after) || n.cleanupGLCalled || n.cleanupGLReturned {
				return errors.New("V2 cleanup did not observe its actual released next RD recording")
			}
		} else if !n.cleanupGLCalled || !n.cleanupGLReturned {
			return errors.New("V2 GL cleanup has no returned no-present backend drain")
		}
		return nil
	}
	if n.failure != 0 || n.phase != 2 || !n.beginCalled || !n.beginReturned ||
		!n.beginErrorKnown || n.beginError != 0 || n.token <= 0 ||
		!n.callbackCalled || !n.callbackReturned || !n.callbackErrorKnown || n.callbackError != 0 ||
		!n.ordinaryEntered || !n.ordinaryReturned || !n.endCalled || !n.endReturned ||
		!n.endErrorKnown || n.endError != 0 || !n.frameEndCalled || !n.frameEndReturned ||
		!n.displayKnown || n.cleanupAfterFrameEnd || n.cleanupGLCalled || n.cleanupGLReturned {
		return errors.New("V2 successful release lacks the complete BEGIN/DRAW/END/Display prefix")
	}
	d, closed := n.display, state.lastClosed
	if !closed.known || !closed.closed || !closed.endCompleted || closed.identity != state.identity || closed.token != n.token ||
		closed.nonce != f.nonce || closed.earlyFrameID != f.id || closed.earlyConsumer != f.consumer ||
		d.token != n.token || d.window != f.window || d.target != state.identity.renderTarget ||
		d.windowID != f.windowID || d.failure != 0 || !d.blit || !d.presentAccepted {
		return errors.New("V2 Display or closed command scope changed its held frame identity")
	}
	if state.identity.backend == "rd" {

		if d.backend != 3 || !d.submitted || !d.fenceSubmitted || n.recordingSerial < f.acquireRecording ||
			!state.rd.recordingOpen ||
			state.rd.frameSubmissionFailed || state.rd.recordingSerial <= n.recordingSerial {
			return errors.New("V2 Display lacks its actual Vulkan next recording and submitted fence")
		}
	} else if d.backend != 2 || !d.swapCalled {
		return errors.New("V2 GL Display lacks its actual accepted EGL swap")
	}
	return nil
}
