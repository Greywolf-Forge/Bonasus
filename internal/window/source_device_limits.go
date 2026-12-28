//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "source_device_limits.h"
*/
import "C"

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (w *Window) currentSourceVulkanLimits() (presentation.SourceVulkanLimits, error) {
	if err := w.check(); err != nil {
		return presentation.SourceVulkanLimits{}, err
	}

	if (w.drawRunning || w.rendererHeld) && w.drawLimits != nil {
		return *w.drawLimits, nil
	}
	var out C.x5_source_vulkan_limits
	var failure C.x5_win_error
	if C.x5_window_source_vulkan_limits_v1(w.native, &out, &failure) == 0 {
		w.textures.invalidateCurrentSamplerSRGB()
		w.invalidateCurrentSourceCameraState()
		return presentation.SourceVulkanLimits{}, &nap.UnsupportedCurrent{Operation: C.GoString(&failure.text[0])}
	}
	limits := presentation.SourceVulkanLimits{
		APIVersion: uint32(out.api_version), DriverVersion: uint32(out.driver_version),
		VendorID: uint32(out.vendor_id), DeviceID: uint32(out.device_id), DeviceType: uint32(out.device_type),
		PerStageSampledImages: uint32(out.per_stage_sampled_images), DescriptorSetSampledImages: uint32(out.descriptor_set_sampled_images),
		PerStageSamplers: uint32(out.per_stage_samplers), DescriptorSetSamplers: uint32(out.descriptor_set_samplers),
		PerStageUniformBuffers: uint32(out.per_stage_uniform_buffers), DescriptorSetUniformBuffers: uint32(out.descriptor_set_uniform_buffers),
		PerStageStorageBuffers: uint32(out.per_stage_storage_buffers), DescriptorSetStorageBuffers: uint32(out.descriptor_set_storage_buffers),
		PerStageStorageImages: uint32(out.per_stage_storage_images), DescriptorSetStorageImages: uint32(out.descriptor_set_storage_images),
		BoundDescriptorSets: uint32(out.bound_descriptor_sets), PushConstantsBytes: uint32(out.push_constants_bytes), UniformBufferBytes: uint32(out.uniform_buffer_bytes),
		PerStageResources: uint32(out.per_stage_resources), FragmentOutputAttachments: uint32(out.fragment_output_attachments),
		ColorAttachments: uint32(out.color_attachments), FragmentCombinedOutputResources: uint32(out.fragment_combined_output_resources),
	}
	if w.drawRunning || w.rendererHeld {
		w.drawLimits = &limits
	}
	return limits, nil
}

func (w *Window) observeForwardSourceDeviceCapabilities(observe func() (presentation.SourceVulkanLimits, error)) (presentation.SourceDeviceCapabilities, error) {
	limits, err := observe()
	failed := presentation.SourceDeviceCapabilities{Established: true, Vulkan: limits}
	if err != nil {
		w.textures.invalidateCurrentSamplerSRGB()
		w.invalidateCurrentSourceCameraState()
		return failed, err
	}
	observed := presentation.SourceDeviceCapabilities{
		Established: true, Success: true, Profile: presentation.SourceDeviceProfileForwardPlusSource4x4,
		MaxTextureBlendStages: 4, MaxSimultaneousTextures: 4, Vulkan: limits,
	}
	if err := observed.Validate(); err != nil {
		w.textures.invalidateCurrentSamplerSRGB()
		w.invalidateCurrentSourceCameraState()
		return failed, &nap.UnsupportedCurrent{Operation: err.Error()}
	}
	return observed, nil
}
