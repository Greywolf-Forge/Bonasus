//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "source_draw_native.h"
*/
import "C"

func (w *Window) beginSourceRenderNormal7(token int64, group, image uint64, packed uint32,
	depth float32, stencil uint32) (sourceNormal7BeginResult, error) {
	var out C.x5_source_normal7_begin_v1
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_source_normal7_begin(w.native, C.int64_t(token), C.uint64_t(group),
			C.uint64_t(image), C.uint32_t(packed), C.float(depth), C.uint32_t(stencil), &out, &failure)
	})
	c := out.color
	return sourceNormal7BeginResult{
		color: sourceRenderColorResult{
			sourceNativeOutcome: sourceNativeOutcome{c.called != 0, c.known != 0, c.completed != 0},
			privateImageColorPrefix: privateImageColorPrefix{
				beginCalled: c.prefix.begin_called != 0, bindingKnown: c.prefix.binding_known != 0,
				bindingAcquired: c.prefix.binding_acquired != 0, clearKnown: c.prefix.color_known != 0,
				clearCalled: c.prefix.color_clear_called != 0, clearResult: c.prefix.color_clear_result != 0},
			token: int64(c.token), nonce: int64(c.nonce), scopeMatches: c.scope_matches != 0,
			commandFinished: c.command_finished != 0},
		reference: sourceRendererGroupReference{kind: sourceRendererPrivateImageGroup,
			window: uint64(out.window), group: uint64(out.group),
			texture: uint64(out.image), renderTarget: uint64(out.render_target)},
		frame:              privateSceneNativeFrameValue(out.frame),
		depthStencilCalled: out.depth_stencil_called != 0, depthStencilResult: out.depth_stencil_result != 0,
		attachmentsObserved: out.attachments_observed != 0,
		generation:          int64(out.generation), clearSerial: int64(out.clear_serial), initializedAspects: int64(out.initialized_aspects),
	}, privateSceneNativeResult(ok, &failure, unwind)
}

func (w *Window) drawSourceRenderNormal7(token int64, group uint64,
	operations []currentSourceNativeOperation) (sourceNormal7DrawResult, error) {
	var result sourceNormal7DrawResult
	nativeOperations, nativeInstances, err := encodeCurrentSourceOperations(operations)
	if err != nil {
		return result, err
	}
	var op *C.x5_source_draw_operation_v1
	var instance *C.x5_source_draw_instance_v1
	if len(nativeOperations) != 0 {
		op = &nativeOperations[0]
	}
	if len(nativeInstances) != 0 {
		instance = &nativeInstances[0]
	}
	var out C.x5_source_normal7_draw_v1
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_source_normal7_draw(w.native, C.int64_t(token), C.uint64_t(group),
			op, C.size_t(len(nativeOperations)), instance, C.size_t(len(nativeInstances)), &out, &failure)
	})
	result = sourceNormal7DrawResult{
		called: out.called != 0, known: out.known != 0, scopeMatches: out.scope_matches != 0,
		commandFinished: out.command_finished != 0, lastRecording: out.last_recording != 0,
		token: int64(out.token), nonce: int64(out.nonce),
		operationCount: int64(out.operation_count), operationsCompleted: int64(out.operations_completed),
		generation: int64(out.generation), clearSerial: int64(out.clear_serial), initializedAspects: int64(out.initialized_aspects),
		reference: sourceRendererGroupReference{kind: sourceRendererPrivateImageGroup,
			window: uint64(out.window), group: uint64(out.group),
			texture: uint64(out.image), renderTarget: uint64(out.render_target)},
		frame:           privateSceneNativeFrameValue(out.frame),
		provenanceKnown: out.provenance_known != 0,
		producer:        sourceNormalProducerValue(out.producer),
		provenanceError: C.GoString(&out.provenance_error.text[0]),
	}
	return result, privateSceneNativeResult(ok, &failure, unwind)
}
