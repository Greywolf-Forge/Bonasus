// SPDX-License-Identifier: MIT
package presentation

import "errors"

type SourceDeviceProfile uint8

const (
	SourceDeviceProfileUnknown SourceDeviceProfile = iota
	SourceDeviceProfileTypedSource4x4
	SourceDeviceProfileForwardPlusSource4x4
)

type SourceDeviceCapabilities struct {
	Established             bool
	Success                 bool
	Profile                 SourceDeviceProfile
	MaxTextureBlendStages   uint32
	MaxSimultaneousTextures uint32
	NativeTextureUnits      uint32
	Vulkan                  SourceVulkanLimits
}

func (c SourceDeviceCapabilities) Validate() error {
	if !c.Established || !c.Success {
		return errors.New("source device capabilities were not successfully observed")
	}
	if c.MaxTextureBlendStages != 4 {
		return errors.New("typed SOURCE profile requires exactly four source blender stages")
	}
	if c.MaxSimultaneousTextures != 4 {
		return errors.New("typed SOURCE profile requires exactly four simultaneous bindings")
	}
	switch c.Profile {
	case SourceDeviceProfileTypedSource4x4:
		if c.Vulkan != (SourceVulkanLimits{}) {
			return errors.New("GLES source profile contains foreign Vulkan limits")
		}
		if c.NativeTextureUnits < 15 {
			return errors.New("typed SOURCE profile lacks four material units after eleven reserved GLES units")
		}
		return nil
	case SourceDeviceProfileForwardPlusSource4x4:
		if c.NativeTextureUnits != 0 {
			return errors.New("Forward+ source profile contains foreign GLES texture units")
		}
		return c.Vulkan.ValidateMaterial(uint64(c.MaxSimultaneousTextures), 0)
	default:
		return errors.New("source device capability profile is unqualified")
	}
}
