//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"fmt"

	"bonasusx5/internal/nap"
)

const currentSamplerSRGBCapacity = 16

type CurrentSamplerSRGBState struct {
	Observed bool
	Value    uint32
}

func (w *Window) CurrentSamplerSRGB(sampler uint32) (CurrentSamplerSRGBState, error) {
	if err := w.check(); err != nil {
		return CurrentSamplerSRGBState{}, err
	}
	if sampler >= uint32(len(w.textures.samplerSRGB)) {
		return CurrentSamplerSRGBState{}, &nap.UnsupportedCurrent{Operation: fmt.Sprintf("sampler s%d is outside the qualified SRGBTEXTURE observation", sampler)}
	}
	return w.textures.samplerSRGB[sampler], nil
}

func (w *Window) ResetCurrentSamplerSRGB() error {
	if err := w.check(); err != nil {
		return err
	}
	return w.resetCurrentSamplerSRGB(w.PlotShaderPrograms)
}

func (w *Window) ResetCurrentSamplerSRGBFromSource(maxTextureBlendStages uint32) error {
	if err := w.check(); err != nil {
		return err
	}
	return w.resetCurrentSamplerSRGBFromSource(maxTextureBlendStages, func() (uint32, error) {
		actual, err := w.RendererIdentity()
		if err != nil {
			return 0, err
		}
		if actual.Backend == RendererForwardPlus {
			caps, err := w.ObserveSourceDeviceCapabilities()
			if err != nil {
				return 0, err
			}
			return caps.MaxTextureBlendStages, nil
		}
		available, nativeCapacity, err := w.currentShaderCapabilities()
		if err != nil {
			return 0, err
		}
		if !available {
			return 0, &nap.UnsupportedCurrent{Operation: "sampler SRGBTEXTURE reset lacks the qualified GLES receiver"}
		}
		return nativeCapacity, nil
	})
}

func (w *Window) resetCurrentSamplerSRGB(capability func() (bool, error)) error {
	return w.resetCurrentSamplerSRGBFromSource(2, func() (uint32, error) {
		available, err := capability()
		if err != nil {
			return 0, err
		}
		if !available {
			return 0, &nap.UnsupportedCurrent{Operation: "sampler SRGBTEXTURE reset lacks the qualified two-sampler receiver"}
		}
		return 2, nil
	})
}

func (w *Window) resetCurrentSamplerSRGBFromSource(sourceCount uint32, capability func() (uint32, error)) error {
	if sourceCount < 2 || sourceCount > currentSamplerSRGBCapacity {
		w.textures.invalidateCurrentSamplerSRGB()
		return &nap.UnsupportedCurrent{Operation: fmt.Sprintf("source sampler reset count %d is outside the qualified initialized bank", sourceCount)}
	}
	for sampler := uint32(0); sampler < sourceCount; sampler++ {
		w.textures.samplerSRGB[sampler] = CurrentSamplerSRGBState{}
	}
	nativeCapacity, err := capability()
	if err != nil {
		w.textures.invalidateCurrentSamplerSRGB()
		return err
	}
	if nativeCapacity < sourceCount {
		w.textures.invalidateCurrentSamplerSRGB()
		return &nap.UnsupportedCurrent{Operation: fmt.Sprintf("native sampler capacity %d cannot cover source reset count %d", nativeCapacity, sourceCount)}
	}
	for sampler := uint32(0); sampler < sourceCount; sampler++ {
		w.textures.samplerSRGB[sampler] = CurrentSamplerSRGBState{Observed: true, Value: 0}
	}
	return nil
}

func (w *Window) initializeCurrentSamplerSRGBForNewDevice(identity func() (RendererIdentity, error), capability func() (bool, uint32, error)) error {
	w.textures.invalidateCurrentSamplerSRGB()
	if _, err := observeCurrentSourceDeviceContext(identity, capability); err != nil {
		return err
	}
	for sampler := range w.textures.samplerSRGB {
		w.textures.samplerSRGB[sampler] = CurrentSamplerSRGBState{Observed: true, Value: 0}
	}
	return nil
}

func (w *Window) InvalidateCurrentSamplerSRGB() error {
	if err := w.check(); err != nil {
		return err
	}
	w.textures.invalidateCurrentSamplerSRGB()
	return nil
}

func (c *textureCache) invalidateCurrentSamplerSRGB() {
	c.samplerSRGB = [currentSamplerSRGBCapacity]CurrentSamplerSRGBState{}
}

func (w *Window) requireCurrentSamplerSRGB(sampler, value uint32) error {
	if err := w.check(); err != nil {
		return err
	}
	return w.textures.requireCurrentSamplerSRGB(sampler, value)
}

func (c *textureCache) requireCurrentSamplerSRGB(sampler, value uint32) error {
	if sampler >= uint32(len(c.samplerSRGB)) || value > 1 {
		return &nap.UnsupportedCurrent{Operation: fmt.Sprintf("sampler s%d SRGBTEXTURE=%d is outside the qualified observation", sampler, value)}
	}
	state := c.samplerSRGB[sampler]
	if !state.Observed {
		return &nap.UnsupportedCurrent{Operation: fmt.Sprintf("sampler s%d SRGBTEXTURE11 is unobserved", sampler)}
	}
	if state.Value != value {
		return &nap.UnsupportedCurrent{Operation: fmt.Sprintf("sampler s%d SRGBTEXTURE11=%d differs from required %d", sampler, state.Value, value)}
	}
	return nil
}
