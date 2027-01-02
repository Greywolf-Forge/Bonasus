//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "source_draw_native.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"unsafe"
)

const (
	sourceStencilWrite = iota
	sourceStencilObserve
	sourceStencilInvalidate
)

func (w *Window) sourceStencilState(operation int, state, value uint32) ([3]uint32, error) {
	var zero [3]uint32
	if err := w.check(); err != nil {
		return zero, err
	}
	if operation == sourceStencilWrite && state == 59 {
		actual, err := w.RendererIdentity()
		if err != nil {
			return zero, err
		}
		value, err = sourceStencilWriteMask(actual, value)
		if err != nil {
			return zero, err
		}
	}
	var words [3]C.uint32_t
	var accepted, ok C.int
	var failure C.x5_win_error
	unwind := w.withNativeCall(func() {
		ok = C.x5_source_stencil_state_v1(w.native, C.int(operation), C.uint32_t(state), C.uint32_t(value), &words[0], &accepted, &failure)
	})
	if err := privateSceneNativeResult(ok, &failure, unwind); err != nil {
		return zero, err
	}
	if accepted == 0 {
		return zero, fmt.Errorf("renderer refused source stencil state %d=%d", state, value)
	}
	return [3]uint32{uint32(words[0]), uint32(words[1]), uint32(words[2])}, nil
}

type currentSourceNativeInstance struct {
	objectID   uint64
	materialID uint64
	stencil    [11]uint32
}

type currentSourceNativeOperation struct {
	occurrence   uint64
	clear        bool
	sourceCamera bool
	camera       privateSceneCameraPacket
	instances    []currentSourceNativeInstance
	clearMask    uint32
	clearDepth   float32
	clearStencil uint32
}

func (w *Window) publishCurrentSourceDrawSequence(port nodeRef, operations []currentSourceNativeOperation) error {
	return w.publishCurrentSourceTargetSequence(port, 0, operations)
}

func (w *Window) publishPrivateImageGroupSequence(group uint64, operations []currentSourceNativeOperation) error {
	return w.publishCurrentSourceTargetSequence(nil, group, operations)
}

func (w *Window) publishCurrentSourceTargetSequence(port nodeRef, group uint64, operations []currentSourceNativeOperation) error {
	if err := w.check(); err != nil {
		return err
	}
	if (port == nil) == (group == 0) {
		return errors.New("source Draws require exactly one actual target")
	}
	nativeOperations, nativeInstances, err := encodeCurrentSourceOperations(operations)
	if err != nil {
		return err
	}
	var operationPointer *C.x5_source_draw_operation_v1
	var instancePointer *C.x5_source_draw_instance_v1
	if len(nativeOperations) != 0 {
		operationPointer = &nativeOperations[0]
	}
	if len(nativeInstances) != 0 {
		instancePointer = &nativeInstances[0]
	}
	var accepted C.int
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		if group != 0 {
			ok = C.x5_source_draw_group_sequence_v1(w.native, C.uint64_t(group),
				operationPointer, C.size_t(len(nativeOperations)),
				instancePointer, C.size_t(len(nativeInstances)), &accepted, &failure)
		} else {
			ok = C.x5_source_draw_sequence_v1(w.native, unsafe.Pointer(port),
				operationPointer, C.size_t(len(nativeOperations)),
				instancePointer, C.size_t(len(nativeInstances)), &accepted, &failure)
		}
	})
	if err := privateSceneNativeResult(ok, &failure, unwind); err != nil {
		return err
	}
	if accepted == 0 {
		return errors.New("provider refused the current source Draws publication")
	}
	return nil
}

func encodeCurrentSourceOperations(operations []currentSourceNativeOperation) ([]C.x5_source_draw_operation_v1, []C.x5_source_draw_instance_v1, error) {
	if len(operations) > math.MaxInt32 {
		return nil, nil, errors.New("source Draws exceed native Array index storage")
	}
	count := 0
	for _, operation := range operations {
		if len(operation.instances) > math.MaxInt32-count {
			return nil, nil, errors.New("source instances exceed native Array index storage")
		}
		count += len(operation.instances)
	}
	nativeOperations := make([]C.x5_source_draw_operation_v1, len(operations))
	nativeInstances := make([]C.x5_source_draw_instance_v1, count)
	cursor := 0
	for index, operation := range operations {
		out := &nativeOperations[index]
		out.occurrence = C.uint64_t(operation.occurrence)
		if operation.sourceCamera {
			out.source_camera = 1
		}
		out.first_instance = C.uint32_t(cursor)
		out.instance_count = C.uint32_t(len(operation.instances))
		if operation.clear {
			out.kind = 1
		}
		for i, value := range operation.camera.rawView {
			out.view[i] = C.float(value)
		}
		for i, value := range operation.camera.rawProjection {
			out.projection[i] = C.float(value)
		}
		for i, value := range operation.camera.pixelViewport {
			out.viewport[i] = C.int32_t(value)
		}
		if operation.camera.orthographic {
			out.orthogonal = 1
		}
		out.clear_mask = C.uint32_t(operation.clearMask)
		out.clear_depth = C.float(operation.clearDepth)
		out.clear_stencil = C.uint32_t(operation.clearStencil)
		for _, instance := range operation.instances {
			cell := &nativeInstances[cursor]
			cell.object_id = C.uint64_t(instance.objectID)
			cell.material_id = C.uint64_t(instance.materialID)
			for i, word := range instance.stencil {
				cell.stencil[i] = C.uint32_t(word)
			}
			cursor++
		}
	}
	return nativeOperations, nativeInstances, nil
}

func (w *Window) currentSourceInstanceIdentity(part *spatialPart) (uint64, error) {
	if _, err := w.checkSpatialPartTarget(part, false); err != nil {
		return 0, err
	}
	return w.validatedSourceInstanceID(part)
}

func (w *Window) validatedSourceInstanceID(part *spatialPart) (uint64, error) {
	if part == nil || part.node == nil || !part.visible {
		return 0, errors.New("source occurrence has no visible completed native part")
	}
	if part.displayTarget.id != 0 {

		return part.displayInstance, nil
	}
	s := scene{w: w}
	id := s.integer(part.node, "get_instance_id")
	if s.err != nil {
		return 0, s.err
	}
	if id <= 0 {
		return 0, fmt.Errorf("source occurrence has invalid native ObjectDB identity %d", id)
	}
	return uint64(id), nil
}

func (w *Window) snapshotCurrentSourceMaterial(part *spatialPart, instance uint64, isolated bool, candidate uint64) (uint64, error) {
	if part == nil || part.material == nil {
		return 0, errors.New("source part has no completed writer material")
	}
	var isolatedCopy C.int
	if isolated {
		isolatedCopy = 1
	}
	var id, created C.uint64_t
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_source_draw_material_snapshot_v3(w.native, C.uint64_t(instance),
			unsafe.Pointer(part.material), isolatedCopy, C.uint64_t(candidate), &id, &created, &failure)
	})
	if w.measureAssets {
		w.unitDrawWork.SourceSnapshotMaterialsCreated += uint64(created)
	}
	if err := privateSceneNativeResult(ok, &failure, unwind); err != nil {
		return 0, err
	}
	if id == 0 {
		return 0, errors.New("source material snapshot has no completed native identity")
	}
	return uint64(id), nil
}

func (w *Window) beginWaterGroupObservation() error {
	if C.x5_water_group_observation_begin(w.native) == 0 {
		return errors.New("overlapping water group observations")
	}
	return nil
}
func (w *Window) endWaterGroupObservation() { C.x5_water_group_observation_end(w.native) }

func (w *Window) beginWorldOutput() error {
	if C.x5_world_output_begin(w.native) == 0 {
		return errors.New("overlapping WORLD output observations")
	}
	return nil
}
func (w *Window) endWorldOutput() { C.x5_world_output_end(w.native) }
