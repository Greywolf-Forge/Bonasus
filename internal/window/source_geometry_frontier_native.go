//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "source_geometry_frontier_native.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

type sourceGeometryDraw struct {
	CommandIndex, DrawIndex, SurfaceIndex     int64
	Framebuffer, Pipeline, Shader, UniformSet uint64
	PipelineDriver, UniformSetDriver          uint64
	ColorPassFlags, InstanceCount, Repeat     uint32
	ColorPass, Indirect                       bool
}

type sourceGeometryInstance struct {
	Instance, ObjectID     uint64
	Status, Reason         string
	CullSeen, CullAdmitted bool
	Draws                  []sourceGeometryDraw
}

type sourceGeometryFrontier struct {
	Called, Armed, Known, Complete                                                      bool
	CullComplete, RendererComplete, CameraClosed, ViewportClosed, PhysicalRecordingOnly bool
	Window                                                                              SourceWindowRID
	Token, RecordingSerial, CommandFrame                                                int64
	ConsumerViewport                                                                    SourceViewportRID
	ConsumerRenderTarget                                                                SourceRenderTargetRID
	Camera, Scenario, RasterFrame, RenderPass                                           uint64
	VisibleLayers                                                                       uint32
	Error                                                                               string
	Instances                                                                           []sourceGeometryInstance
}

func geometryFrontierString(pointer *C.char, size C.size_t) (string, error) {
	n, err := sourceProvenanceLength(size, unsafe.Pointer(pointer))
	if err != nil {
		return "", err
	}
	return string(unsafe.Slice((*byte)(unsafe.Pointer(pointer)), n)), nil
}

func geometryFrontierValue(v *C.x5_geometry_frontier_v1) (sourceGeometryFrontier, error) {
	out := sourceGeometryFrontier{
		Called: v.called != 0, Armed: v.armed != 0, Known: v.known != 0, Complete: v.complete != 0,
		CullComplete: v.cull_complete != 0, RendererComplete: v.renderer_complete != 0,
		CameraClosed: v.camera_closed != 0, ViewportClosed: v.viewport_closed != 0,
		PhysicalRecordingOnly: v.physical_recording_only != 0,
		Window:                SourceWindowRID(v.window), Token: int64(v.token),
		RecordingSerial: int64(v.recording_serial), CommandFrame: int64(v.command_frame),
		ConsumerViewport: SourceViewportRID(v.consumer_viewport), ConsumerRenderTarget: SourceRenderTargetRID(v.consumer_render_target),
		Camera: uint64(v.camera), Scenario: uint64(v.scenario), RasterFrame: uint64(v.raster_frame), RenderPass: uint64(v.render_pass),
		VisibleLayers: uint32(v.visible_layers),
	}
	var err error
	if out.Error, err = geometryFrontierString(v.message, v.message_bytes); err != nil {
		return out, err
	}
	n, err := sourceProvenanceLength(v.instance_count, unsafe.Pointer(v.instances))
	if err != nil || n > 64 {
		return out, errors.Join(err, errors.New("geometry frontier instance storage is outside the R6 contract"))
	}
	for _, row := range unsafe.Slice(v.instances, n) {
		if row.draw_count > 8 {
			return out, errors.New("geometry frontier draw storage is outside the R6 contract")
		}
		reason, err := geometryFrontierString(row.reason, row.reason_bytes)
		if err != nil {
			return out, err
		}
		status := "unknown"
		switch row.status {
		case 0:
		case 1:
			status = "culled"
		case 2:
			status = "submitted"
		default:
			return out, errors.New("geometry frontier status is unavailable")
		}
		entry := sourceGeometryInstance{
			Instance: uint64(row.instance), ObjectID: uint64(row.object_id), Status: status, Reason: reason,
			CullSeen: row.cull_seen != 0, CullAdmitted: row.cull_admitted != 0,
		}
		for _, d := range row.draws[:int(row.draw_count)] {
			entry.Draws = append(entry.Draws, sourceGeometryDraw{
				CommandIndex: int64(d.command_index), DrawIndex: int64(d.draw_index), SurfaceIndex: int64(d.surface_index),
				Framebuffer: uint64(d.framebuffer), Pipeline: uint64(d.pipeline), Shader: uint64(d.shader), UniformSet: uint64(d.uniform_set),
				PipelineDriver: uint64(d.pipeline_driver), UniformSetDriver: uint64(d.uniform_set_driver),
				ColorPassFlags: uint32(d.color_pass_flags), InstanceCount: uint32(d.instance_count), Repeat: uint32(d.repeat),
				ColorPass: d.color_pass != 0, Indirect: d.indirect != 0,
			})
		}
		out.Instances = append(out.Instances, entry)
	}
	if out.Error != "" {
		return out, errors.New(out.Error)
	}
	return out, nil
}

func (w *Window) armSourceGeometryFrontier(token int64, viewport SourceViewportRID, camera nodeRef, objects []uint64) (sourceGeometryFrontier, error, error) {
	var zero sourceGeometryFrontier
	if w == nil || camera == nil || token <= 0 || viewport == 0 || len(objects) == 0 || len(objects) > 64 {
		return zero, errors.New("geometry frontier needs this camera and 1..64 designated instances"), nil
	}
	if err := w.check(); err != nil {
		return zero, nil, err
	}
	ids := make([]C.uint64_t, len(objects))
	for i := range objects {
		ids[i] = C.uint64_t(objects[i])
	}
	var out C.x5_geometry_frontier_v1
	defer C.x5_source_geometry_frontier_dispose(&out)
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_source_geometry_frontier_arm_v1(w.native, C.int64_t(token), C.uint64_t(viewport),
			unsafe.Pointer(camera), &ids[0], C.size_t(len(ids)), &out, &failure)
	})
	value, decode := geometryFrontierValue(&out)

	return value, errors.Join(privateSceneNativeResult(ok, &failure, nil), decode), unwind
}

func (w *Window) querySourceGeometryFrontier(token int64, viewport SourceViewportRID, camera uint64) (sourceGeometryFrontier, error) {
	var zero sourceGeometryFrontier
	if w == nil || token <= 0 || viewport == 0 || camera == 0 {
		return zero, errors.New("geometry frontier query lost its physical tuple")
	}
	if err := w.check(); err != nil {
		return zero, err
	}
	var out C.x5_geometry_frontier_v1
	defer C.x5_source_geometry_frontier_dispose(&out)
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_source_geometry_frontier_query_v1(w.native, C.int64_t(token), C.uint64_t(viewport),
			C.uint64_t(camera), &out, &failure)
	})
	value, decode := geometryFrontierValue(&out)
	return value, errors.Join(privateSceneNativeResult(ok, &failure, unwind), decode)
}
