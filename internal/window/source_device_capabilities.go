//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (w *Window) ObserveSourceDeviceCapabilities() (presentation.SourceDeviceCapabilities, error) {
	if err := w.check(); err != nil {
		return presentation.SourceDeviceCapabilities{}, err
	}
	actual, err := w.RendererIdentity()
	if err != nil {
		w.textures.invalidateCurrentSamplerSRGB()
		w.invalidateCurrentSourceCameraState()
		return presentation.SourceDeviceCapabilities{Established: true}, err
	}
	if actual.Backend == RendererForwardPlus && actual.Method == "forward_plus" && actual.Driver == "vulkan" {
		return w.observeForwardSourceDeviceCapabilities(w.currentSourceVulkanLimits)
	}
	return w.observeSourceDeviceCapabilities(func() (RendererIdentity, error) { return actual, nil }, w.currentShaderCapabilities)
}

func (w *Window) observeSourceDeviceCapabilities(identity func() (RendererIdentity, error), capability func() (bool, uint32, error)) (presentation.SourceDeviceCapabilities, error) {

	actual, err := identity()
	if err != nil || actual.Backend != RendererCompatibility || actual.Method != "gl_compatibility" || actual.Driver != "opengl3" {
		w.textures.invalidateCurrentSamplerSRGB()
		w.invalidateCurrentSourceCameraState()
		if err == nil {
			err = &nap.UnsupportedCurrent{Operation: "GLES source profile requires actual Compatibility GLES"}
		}
		return presentation.SourceDeviceCapabilities{Established: true}, err
	}
	nativeCapacity, err := observeCurrentSourceDeviceContext(func() (RendererIdentity, error) { return actual, nil }, capability)
	failed := presentation.SourceDeviceCapabilities{Established: true, NativeTextureUnits: nativeCapacity}
	if err != nil {
		w.textures.invalidateCurrentSamplerSRGB()
		w.invalidateCurrentSourceCameraState()
		return failed, err
	}
	observed := presentation.SourceDeviceCapabilities{
		Established: true, Success: true, Profile: presentation.SourceDeviceProfileTypedSource4x4,
		MaxTextureBlendStages: 4, MaxSimultaneousTextures: 4, NativeTextureUnits: nativeCapacity,
	}
	if err := observed.Validate(); err != nil {
		w.textures.invalidateCurrentSamplerSRGB()
		return failed, &nap.UnsupportedCurrent{Operation: err.Error()}
	}
	return observed, nil
}

func observeCurrentSourceDeviceContext(identity func() (RendererIdentity, error), capability func() (bool, uint32, error)) (uint32, error) {
	actual, err := identity()
	if err != nil {
		return 0, err
	}
	compatibility := actual.Backend == RendererCompatibility && actual.Method == "gl_compatibility" && actual.Driver == "opengl3"
	forward := actual.Backend == RendererForwardPlus && actual.Method == "forward_plus" && actual.Driver == "vulkan"
	if !compatibility && !forward {
		return 0, &nap.UnsupportedCurrent{Operation: "source device profile requires an actual qualified renderer pair"}
	}
	available, nativeCapacity, err := capability()
	if err != nil {
		return nativeCapacity, err
	}
	if !available {
		return nativeCapacity, &nap.UnsupportedCurrent{Operation: "source device profile lacks a qualified current renderer context"}
	}
	return nativeCapacity, nil
}

func (w *Window) ResetCurrentSamplerSRGBFromCapabilities(observed presentation.SourceDeviceCapabilities) error {
	if err := w.check(); err != nil {
		return err
	}
	return w.resetCurrentSamplerSRGBFromCapabilities(observed, w.ObserveSourceDeviceCapabilities)
}

func (w *Window) resetCurrentSamplerSRGBFromCapabilities(observed presentation.SourceDeviceCapabilities, observe func() (presentation.SourceDeviceCapabilities, error)) error {
	return w.resetCurrentSamplerSRGBFromSource(observed.MaxTextureBlendStages, func() (uint32, error) {
		if err := observed.Validate(); err != nil {
			return 0, &nap.UnsupportedCurrent{Operation: err.Error()}
		}
		actual, err := observe()
		if err != nil {
			return 0, err
		}
		if actual != observed {
			return 0, &nap.UnsupportedCurrent{Operation: "source device capabilities changed before the sampler reset"}
		}

		return actual.MaxTextureBlendStages, nil
	})
}
