//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "source_draw_native.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

func sourceProvenanceLiteral(value C.uint32_t, expected string) string {
	if value != 1 {
		return ""
	}
	return expected
}

func sourceNormalProducerValue(v C.x5_source_normal_producer_v1) SourceNormalProducerWrite {
	return SourceNormalProducerWrite{
		Known:           v.known != 0,
		Backend:         sourceProvenanceLiteral(v.backend, sourceNormalProvenanceBackend),
		Context:         uint64(v.context),
		Owner:           uint64(v.owner),
		Generation:      int64(v.generation),
		ScopeToken:      int64(v.scope_token),
		CommandOwner:    uint64(v.command_owner),
		CommandFrame:    int64(v.command_frame),
		CommandIndex:    int64(v.command_index),
		Texture:         uint64(v.texture),
		View:            uint64(v.view),
		RDTexture:       SourceRDTextureRID(v.rd_texture),
		Tracker:         uint64(v.tracker),
		Mip:             uint32(v.mip),
		Layer:           uint32(v.layer),
		WindowViewport:  SourceWindowRID(v.window_viewport),
		Format:          uint32(v.format),
		FormatNamespace: sourceProvenanceLiteral(v.format_namespace, sourceNormalFormatNamespace),
	}
}

func sourceNormalSampleValue(v C.x5_source_normal_sample_v1) (SourceNormalSampleDependency, error) {
	out := SourceNormalSampleDependency{
		Known:                v.known != 0,
		DependencyAdded:      v.dependency_added != 0,
		CommandOwner:         uint64(v.command_owner),
		CommandFrame:         int64(v.command_frame),
		CommandIndex:         int64(v.command_index),
		ProducerCommandIndex: int64(v.producer_command_index),
		DependencyNodeIndex:  int64(v.dependency_node_index),
		CommandStages:        uint64(v.command_stages),
		Texture:              uint64(v.texture),
		View:                 uint64(v.view),
		RDTexture:            SourceRDTextureRID(v.rd_texture),
		Tracker:              uint64(v.tracker),
		DependencyTracker:    uint64(v.dependency_tracker),
		WindowViewport:       SourceWindowRID(v.window_viewport),
		ConsumerViewport:     SourceViewportRID(v.consumer_viewport),
		ConsumerRenderTarget: SourceRenderTargetRID(v.consumer_render_target),
		UniformSet:           SourceRDUniformSetRID(v.uniform_set),
		UniformSetDriver:     uint64(v.uniform_set_driver),
		Shader:               SourceRDShaderRID(v.shader),
		ShaderDriver:         uint64(v.shader_driver),
		Pipeline:             SourceRDPipelineRID(v.pipeline),
		PipelineDriver:       uint64(v.pipeline_driver),
		DrawIndex:            int64(v.draw_index),
		Indirect:             v.indirect != 0,
		SetIndex:             uint32(v.set_index),
		Binding:              uint32(v.binding),
		ArrayIndex:           uint32(v.array_index),
		Mip:                  uint32(v.mip),
		Layer:                uint32(v.layer),
		MipCount:             uint32(v.mip_count),
		LayerCount:           uint32(v.layer_count),
		Format:               uint32(v.format),
		Fallback:             v.fallback != 0,
		SameImage:            v.same_image != 0,
		FormatNamespace:      sourceProvenanceLiteral(v.format_namespace, sourceNormalFormatNamespace),

		DependencyPathPresent:  v.dependency_path_present != 0,
		DependencyPathComplete: v.dependency_path_complete != 0,
	}
	count, err := sourceProvenanceLength(v.dependency_path_count, unsafe.Pointer(v.dependency_path))
	if err != nil {
		return out, err
	}
	if out.DependencyPathPresent {
		out.DependencyPath = make([]SourceNormalDependencyEdge, count)
		for i, edge := range unsafe.Slice(v.dependency_path, count) {
			out.DependencyPath[i] = SourceNormalDependencyEdge{
				FromCommandIndex: int64(edge.from_command_index),
				ToCommandIndex:   int64(edge.to_command_index),
				NodeIndex:        int64(edge.node_index),
			}
		}
	} else if out.DependencyPathComplete || count != 0 {
		return out, errors.New("native provenance path has no presence marker")
	}
	return out, nil
}

func sourceNormalMaterialEntryValue(v C.x5_source_normal_material_entry_v1) SourceNormalMaterialBindingEntry {
	return SourceNormalMaterialBindingEntry{
		Known:           v.known != 0,
		Binding:         uint32(v.binding),
		ArrayIndex:      uint32(v.array_index),
		RDTexture:       SourceRDTextureRID(v.rd_texture),
		Texture:         uint64(v.texture),
		View:            uint64(v.view),
		Tracker:         uint64(v.tracker),
		RootTracker:     uint64(v.root_tracker),
		Mip:             uint32(v.mip),
		Layer:           uint32(v.layer),
		MipCount:        uint32(v.mip_count),
		LayerCount:      uint32(v.layer_count),
		Format:          uint32(v.format),
		FormatNamespace: sourceProvenanceLiteral(v.format_namespace, sourceNormalFormatNamespace),
		Fallback:        v.fallback != 0,
		ParameterName:   string(unsafe.Slice((*byte)(unsafe.Pointer(v.parameter_name)), int(v.parameter_name_bytes))),
	}
}

func sourceProvenanceLength(n C.size_t, pointer unsafe.Pointer) (int, error) {
	if uint64(n) > uint64(^uint(0)>>1) || (n != 0 && pointer == nil) {
		return 0, errors.New("native provenance snapshot length/pointer is invalid")
	}
	return int(n), nil
}

func (w *Window) querySourceNormalProvenance(token int64, group uint64) (SourceNormalProvenance, error) {
	var result SourceNormalProvenance
	if err := w.check(); err != nil {
		return result, err
	}
	var out C.x5_source_normal_provenance_v1
	defer C.x5_source_normal_provenance_dispose(&out)
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_source_normal_provenance(w.native, C.int64_t(token), C.uint64_t(group), &out, &failure)
	})
	result = SourceNormalProvenance{
		Called: out.called != 0, Known: out.known != 0, Token: int64(out.token),
		WindowViewport: SourceWindowRID(out.window), Group: SourceGroupRID(out.group), Image: SourceImageRID(out.image),
		Producer: sourceNormalProducerValue(out.producer),
	}
	count, sizeErr := sourceProvenanceLength(out.sample_count, unsafe.Pointer(out.samples))
	if sizeErr == nil {
		rows := unsafe.Slice(out.samples, count)
		result.Samples = make([]SourceNormalSampleDependency, count)
		for i := range rows {
			result.Samples[i], sizeErr = sourceNormalSampleValue(rows[i])
			if sizeErr != nil {
				break
			}
		}
	}
	if sizeErr != nil {
		result.Known = false
	}
	return result, errors.Join(privateSceneNativeResult(ok, &failure, unwind), sizeErr)
}

func (w *Window) querySourceNormalMaterialBinding(token int64, material SourceRSMaterialRID) (SourceNormalMaterialBinding, error) {
	var result SourceNormalMaterialBinding
	if err := w.check(); err != nil {
		return result, err
	}
	var out C.x5_source_normal_material_binding_v1
	defer C.x5_source_normal_material_binding_dispose(&out)
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_source_normal_material_binding(w.native, C.int64_t(token), C.uint64_t(material), &out, &failure)
	})
	result = SourceNormalMaterialBinding{
		Called: out.called != 0, Known: out.known != 0, ExpectationOnly: out.expectation_only != 0,
		Material: SourceRSMaterialRID(out.material), Context: uint64(out.context), Owner: uint64(out.owner),
		Generation: int64(out.generation), ScopeToken: int64(out.scope_token),
		CommandOwner: uint64(out.command_owner), CommandFrame: int64(out.command_frame),
		WindowViewport: SourceWindowRID(out.window_viewport),
		UniformSet:     SourceRDUniformSetRID(out.uniform_set), UniformSetDriver: uint64(out.uniform_set_driver),
		LayoutFormat: uint32(out.layout_format), LayoutShader: SourceRDShaderRID(out.layout_shader),
		SetIndex: uint32(out.set_index),
	}
	count, sizeErr := sourceProvenanceLength(out.binding_count, unsafe.Pointer(out.bindings))
	if sizeErr == nil {
		rows := unsafe.Slice(out.bindings, count)
		result.Bindings = make([]SourceNormalMaterialBindingEntry, count)
		for i := range rows {
			if _, e := sourceProvenanceLength(rows[i].parameter_name_bytes, unsafe.Pointer(rows[i].parameter_name)); e != nil {
				sizeErr = e
				result.Known = false
				break
			}
			result.Bindings[i] = sourceNormalMaterialEntryValue(rows[i])
		}
	} else {
		result.Known = false
	}
	return result, errors.Join(privateSceneNativeResult(ok, &failure, unwind), sizeErr)
}
