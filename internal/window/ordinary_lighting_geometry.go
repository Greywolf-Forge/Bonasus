//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "bonasusx5/internal/presentation"

func (p *GeometryResidency) ResetOrdinaryLighting() error {
	if err := p.check(); err != nil {
		return err
	}
	return p.w.ResetOrdinaryLighting()
}

func (p *GeometryResidency) InvalidateOrdinaryLighting() error {
	if err := p.check(); err != nil {
		return err
	}
	return p.w.InvalidateOrdinaryLighting()
}

func (p *GeometryResidency) ResetCurrentSamplerSRGB() error {
	if err := p.check(); err != nil {
		return err
	}
	return p.w.ResetCurrentSamplerSRGB()
}

func (p *GeometryResidency) ResetCurrentSamplerSRGBFromSource(maxTextureBlendStages uint32) error {
	if err := p.check(); err != nil {
		return err
	}
	return p.w.ResetCurrentSamplerSRGBFromSource(maxTextureBlendStages)
}

func (p *GeometryResidency) ResetCurrentSamplerSRGBFromCapabilities(observed presentation.SourceDeviceCapabilities) error {
	if err := p.check(); err != nil {
		return err
	}
	return p.w.ResetCurrentSamplerSRGBFromCapabilities(observed)
}

func (p *GeometryResidency) InvalidateCurrentSamplerSRGB() error {
	if err := p.check(); err != nil {
		return err
	}
	return p.w.InvalidateCurrentSamplerSRGB()
}
