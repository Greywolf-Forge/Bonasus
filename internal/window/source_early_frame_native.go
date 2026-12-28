//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "source_renderer_frame_native.h"
*/
import "C"

import "unsafe"

func sourceEarlyFrameValue(v C.x5_source_early_frame_v2) sourceEarlyFrameState {
	out := sourceEarlyFrameState{
		sourceNativeOutcome: sourceNativeOutcome{v.called != 0, false, v.completed != 0},
		contextMatches:      v.context_matches != 0, acquired: v.acquired != 0, released: v.released != 0,
		releaseCalled: v.release_called != 0, releaseError: int64(v.release_error),
		callbackV2: v.callback_v2 != 0, commandAttempted: v.command_admission_attempted != 0,
		window: uint64(v.window), consumer: uint64(v.consumer), id: int64(v.frame_id), nonce: int64(v.nonce),
		acquireRecording: int64(v.acquire_recording_serial), commandToken: int64(v.command_token),
		windowID: int64(v.window_id), renderThread: int64(v.render_thread), glContext: int64(v.gl_context),
		device: int64(v.rd_device), driver: int64(v.rd_driver), failure: int64(v.error),
		nativeWidth: int32(v.native_width), nativeHeight: int32(v.native_height),
	}
	count := uint64(v.chain_count)
	if count > uint64(int(^uint(0)>>1))/uint64(unsafe.Sizeof(sourceEarlyViewport{})) ||
		(count != 0 && v.chain == nil) {
		return out
	}
	rows := unsafe.Slice(v.chain, int(count))
	out.chain = make([]sourceEarlyViewport, len(rows))
	for i, row := range rows {
		out.chain[i] = sourceEarlyViewport{
			viewport: uint64(row.viewport), parent: uint64(row.parent), target: uint64(row.render_target),
			texture: uint64(row.texture), linear: uint64(row.rd_linear), srgb: uint64(row.rd_srgb),
			color: uint64(row.rd_color), msaa: uint64(row.rd_msaa), glTexture: uint64(row.gl_texture),
			windowID: int64(row.window_id), width: int32(row.width), height: int32(row.height),
		}
	}
	out.known = v.known != 0
	return out
}

func (w *Window) acquireSourceEarlyFrame(consumer uint64, nonce int64) (sourceEarlyFrameState, error) {
	var out C.x5_source_early_frame_v2
	defer C.x5_source_early_frame_v2_release(&out)
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_source_early_frame_v2_acquire(w.native, C.uint64_t(consumer), C.int64_t(nonce), &out, &failure)
	})
	return sourceEarlyFrameValue(out), privateSceneNativeResult(ok, &failure, unwind)
}
