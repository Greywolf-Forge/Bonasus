// SPDX-License-Identifier: MIT
package presentation

import "fmt"

type SourceVulkanLimits struct {
	APIVersion, DriverVersion, VendorID, DeviceID, DeviceType      uint32
	PerStageSampledImages, DescriptorSetSampledImages              uint32
	PerStageSamplers, DescriptorSetSamplers                        uint32
	PerStageUniformBuffers, DescriptorSetUniformBuffers            uint32
	PerStageStorageBuffers, DescriptorSetStorageBuffers            uint32
	PerStageStorageImages, DescriptorSetStorageImages              uint32
	BoundDescriptorSets, PushConstantsBytes, UniformBufferBytes    uint32
	PerStageResources, FragmentOutputAttachments, ColorAttachments uint32
	FragmentCombinedOutputResources                                uint32
}

func (v SourceVulkanLimits) ValidateMaterial(materialImages, materialUniformBytes uint64) error {
	if v.APIVersion == 0 {
		return fmt.Errorf("Forward+ actual Vulkan API version was not observed")
	}
	if materialImages > uint64(^uint32(0))-47 {
		return fmt.Errorf("Forward+ material image count %d exceeds the qualified ABI", materialImages)
	}
	images := uint64(47) + materialImages
	uniformBytes := max(uint64(5728), materialUniformBytes)
	checks := []struct {
		name string
		got  uint32
		need uint64
	}{
		{"sampled images per stage", v.PerStageSampledImages, images},
		{"sampled images per pipeline layout", v.DescriptorSetSampledImages, images},
		{"samplers per stage", v.PerStageSamplers, 18},
		{"samplers per pipeline layout", v.DescriptorSetSamplers, 18},
		{"uniform buffers per stage", v.PerStageUniformBuffers, 6},
		{"uniform buffers per pipeline layout", v.DescriptorSetUniformBuffers, 6},
		{"storage buffers per stage", v.PerStageStorageBuffers, 11},
		{"storage buffers per pipeline layout", v.DescriptorSetStorageBuffers, 11},
		{"storage images per stage", v.PerStageStorageImages, 4},
		{"storage images per pipeline layout", v.DescriptorSetStorageImages, 4},
		{"bound descriptor sets", v.BoundDescriptorSets, 4},
		{"push constant bytes", v.PushConstantsBytes, 32},
		{"uniform buffer bytes", v.UniformBufferBytes, uniformBytes},
		{"resources per stage", v.PerStageResources, images + 6 + 11 + 4 + 5},
		{"fragment output attachments", v.FragmentOutputAttachments, 5},
		{"color attachments", v.ColorAttachments, 5},
		{"combined fragment output resources", v.FragmentCombinedOutputResources, 16},
	}
	for _, c := range checks {
		if uint64(c.got) < c.need {
			return fmt.Errorf("Forward+ %s limit %d cannot cover qualified demand %d", c.name, c.got, c.need)
		}
	}
	return nil
}
