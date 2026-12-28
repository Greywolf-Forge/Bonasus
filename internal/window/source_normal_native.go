//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "source_renderer_frame_native.h"
*/
import "C"

func sourceNormalValue(v C.x5_source_normal_frame_v1) sourceNormalState {
	return sourceNormalState{
		version: int64(v.version), beginCalled: v.begin_called != 0, beginReturned: v.begin_returned != 0,
		beginErrorKnown: v.begin_error_known != 0, beginError: int64(v.begin_error),
		cleanupAfterFrameEnd: v.cleanup_after_frame_end != 0, cleanupGLCalled: v.cleanup_gl_called != 0,
		cleanupGLReturned: v.cleanup_gl_returned != 0, early: sourceEarlyFrameValue(v.early),
		available:          v.available != 0,
		known:              v.known != 0,
		registered:         v.registered != 0,
		active:             v.active != 0,
		callbackCalled:     v.callback_called != 0,
		callbackReturned:   v.callback_returned != 0,
		callbackErrorKnown: v.callback_error_known != 0,
		physicalReleased:   v.physical_released != 0,
		ordinaryEntered:    v.ordinary_entered != 0,
		ordinaryReturned:   v.ordinary_returned != 0,
		endCalled:          v.end_called != 0,
		endReturned:        v.end_returned != 0,
		endErrorKnown:      v.end_error_known != 0,
		frameEndCalled:     v.frame_end_called != 0,
		frameEndReturned:   v.frame_end_returned != 0,
		cleanupPending:     v.cleanup_pending != 0,
		cleanupCalled:      v.cleanup_called != 0,
		cleanupReturned:    v.cleanup_returned != 0,
		terminalCalled:     v.terminal_called != 0,
		terminalReturned:   v.terminal_returned != 0,
		terminalDrained:    v.terminal_drained != 0,
		terminalError:      int64(v.terminal_error),
		displayKnown:       v.display_known != 0,
		phase:              int64(v.phase),
		failure:            int64(v.error),
		callbackError:      int64(v.callback_error),
		token:              int64(v.token),
		nonce:              int64(v.nonce),
		windowID:           int64(v.window_id),
		renderThread:       int64(v.render_thread),
		glContext:          int64(v.gl_context),
		recordingSerial:    int64(v.recording_serial),
		endError:           int64(v.end_error),
		cleanupError:       int64(v.cleanup_error),
		window:             uint64(v.window), renderTarget: uint64(v.render_target), texture: uint64(v.texture),
		recordingBefore: sourceRenderRDValue(v.recording_before),
		recordingAfter:  sourceRenderRDValue(v.recording_after),
		display: sourceNormalDisplay{
			token: int64(v.display.token), window: uint64(v.display.window),
			target: uint64(v.display.target), windowID: int64(v.display.window_id),
			backend: int64(v.display.backend), failure: int64(v.display.failure),
			blit: v.display.blit != 0, submitted: v.display.submitted != 0,
			fenceSubmitted: v.display.fence_submitted != 0, swapCalled: v.display.swap_called != 0,
			presentAccepted: v.display.present_accepted != 0, previousPresent: v.display.previous_present != 0,
			suboptimal: v.display.suboptimal != 0,
		},
	}
}
