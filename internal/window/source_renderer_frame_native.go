//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "source_renderer_frame_native.h"
*/
import "C"

const (
	sourceGLSwapBackend = C.X5_DISPLAY_GL_SWAP
	sourceVulkanBackend = C.X5_DISPLAY_VULKAN
)

func sourceRenderIdentityValue(v C.x5_source_render_identity_v1) sourceRenderIdentity {
	backend := ""
	switch v.backend {
	case C.X5_RENDERER_COMPATIBILITY:
		backend = "gl_compatibility"
	case C.X5_RENDERER_FORWARD_PLUS:
		backend = "rd"
	}
	return sourceRenderIdentity{
		window: uint64(v.window), renderTarget: uint64(v.render_target), texture: uint64(v.texture),
		windowID: int64(v.window_id), renderThread: int64(v.render_thread), glContext: int64(v.gl_context),
		width: uint32(v.width), height: uint32(v.height), backend: backend,
	}
}
func sourceRenderRDValue(v C.x5_source_render_rd_v1) sourceRenderRDState {
	return sourceRenderRDState{matches: v.matches != 0, recordingOpen: v.recording_open != 0,
		drawList: v.draw_list != 0, computeList: v.compute_list != 0, raytracingList: v.raytracing_list != 0,
		colorPermit: v.color_permit != 0, geometryPermit: v.geometry_permit != 0,
		frameSubmissionFailed: v.frame_submission_failed != 0, rejectedFrameDrained: v.rejected_frame_drained != 0,
		device: int64(v.device), driver: int64(v.driver), activeToken: int64(v.active_token),
		recordingSerial: int64(v.recording_serial), frameSlot: int64(v.frame_slot),
		framesDrawn: int64(v.frames_drawn), commandBuffer: int64(v.command_buffer),
		pinnedResources: int64(v.pinned_resources),
		frameHoldKnown:  v.frame_hold_known != 0,
		frameHoldToken:  int64(v.frame_hold_token), frameHoldPins: int64(v.frame_hold_pins),
		commandFrameHold: int64(v.command_frame_hold), frameHoldMatches: v.frame_hold_matches != 0}
}
func sourceRenderScopeValue(v C.x5_source_render_scope_v1) sourceRenderScopeResult {
	return sourceRenderScopeResult{
		sourceNativeOutcome: sourceNativeOutcome{v.called != 0, v.known != 0, v.completed != 0},
		identity:            sourceRenderIdentityValue(v.identity), token: int64(v.token), nonce: int64(v.nonce),
		earlyFrameID: int64(v.frame_id), earlyConsumer: uint64(v.consumer),
		active: v.active != 0, closed: v.closed != 0, beginCompleted: v.begin_completed != 0,
		endCalled: v.end_called != 0, endCompleted: v.end_completed != 0,
		contextMatches: v.context_matches != 0, commandPermitActive: v.command_permit_active != 0,
		pinnedResources: int64(v.pinned_resources),
		selectedGroup:   uint64(v.selected_group), selectedImage: uint64(v.selected_image),
		selectedRenderTarget: uint64(v.selected_render_target), rd: sourceRenderRDValue(v.rd),
	}
}
func (w *Window) observeSourceRenderWindow() (sourceRenderWindowState, error) {
	var out C.x5_source_render_window_v1
	defer C.x5_source_render_window_v1_release(&out)
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() { ok = C.x5_source_render_window_v1_read(w.native, &out, &failure) })
	state := sourceRenderWindowState{available: out.available != 0, known: out.known != 0, backendReady: out.backend_ready != 0,
		physicalScopeActive: out.physical_scope_active != 0, identity: sourceRenderIdentityValue(out.identity),
		token: int64(out.token), nonce: int64(out.nonce),
		selectedGroup: uint64(out.selected_group), selectedImage: uint64(out.selected_image),
		selectedRenderTarget: uint64(out.selected_render_target),
		rd:                   sourceRenderRDValue(out.rd), lastClosed: sourceRenderScopeValue(out.last_closed),
		normal: sourceNormalValue(out.normal)}
	return state, privateSceneNativeResult(ok, &failure, unwind)
}
func (w *Window) sourceRenderScopeCall(operation C.int, argument int64) (sourceRenderScopeResult, error) {
	var out C.x5_source_render_scope_v1
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_source_render_scope_v1_call(w.native, operation, C.int64_t(argument), &out, &failure)
	})
	return sourceRenderScopeValue(out), privateSceneNativeResult(ok, &failure, unwind)
}
func (w *Window) beginSourceRenderScope(nonce int64) (sourceRenderScopeResult, error) {
	return w.sourceRenderScopeCall(0, nonce)
}
func (w *Window) beginSourceRenderScopeForFrame(frame int64) (sourceRenderScopeResult, error) {
	return w.sourceRenderScopeCall(3, frame)
}
func (w *Window) observeSourceRenderScope(token int64) (sourceRenderScopeResult, error) {
	return w.sourceRenderScopeCall(1, token)
}
func (w *Window) endSourceRenderScope(token int64) (sourceRenderScopeResult, error) {
	return w.sourceRenderScopeCall(2, token)
}
func (w *Window) beginSourceRenderColor(token int64, group, image uint64, packed uint32) (sourceRenderColorResult, error) {
	var out C.x5_source_render_color_v1
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_source_render_color_v1_begin(w.native, C.int64_t(token), C.uint64_t(group),
			C.uint64_t(image), C.uint32_t(packed), &out, &failure)
	})
	return sourceRenderColorResult{
		sourceNativeOutcome: sourceNativeOutcome{out.called != 0, out.known != 0, out.completed != 0},
		privateImageColorPrefix: privateImageColorPrefix{
			beginCalled: out.prefix.begin_called != 0, bindingKnown: out.prefix.binding_known != 0,
			bindingAcquired: out.prefix.binding_acquired != 0, clearKnown: out.prefix.color_known != 0,
			clearCalled: out.prefix.color_clear_called != 0, clearResult: out.prefix.color_clear_result != 0},
		token: int64(out.token), nonce: int64(out.nonce), scopeMatches: out.scope_matches != 0,
		commandFinished: out.command_finished != 0,
	}, privateSceneNativeResult(ok, &failure, unwind)
}
func (w *Window) endSourceRenderGroup(token int64, group uint64) (sourceRenderGroupEndResult, error) {
	var out C.x5_source_render_group_end_v1
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_source_render_group_v1_end(w.native, C.int64_t(token), C.uint64_t(group), &out, &failure)
	})
	return sourceRenderGroupEndResult{
		sourceNativeOutcome: sourceNativeOutcome{out.called != 0, out.known != 0, out.completed != 0},
		token:               int64(out.token), nonce: int64(out.nonce),
		endCalled: out.end_called != 0, endCompleted: out.end_completed != 0, scopeMatches: out.scope_matches != 0,
	}, privateSceneNativeResult(ok, &failure, unwind)
}
