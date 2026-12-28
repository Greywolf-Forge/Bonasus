//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (p *GeometryResidency) InitializeSourceTextureErrors(process *nap.EffectIssuer) error {
	if err := p.check(); err != nil {
		return err
	}
	if process == nil {
		return errors.New("source error format has no actual process owner")
	}
	w := p.w
	want := nap.SourceTextureErrorBGR565Format()
	if w.rendererIssuer != nil {
		if w.rendererIssuer != process {
			return errors.New("source error format belongs to another initialized process")
		}
		actual, err := process.SourceTextureErrorFormat()
		if err != nil {
			return err
		}
		if actual != want {
			return &nap.UnsupportedCurrent{Operation: "live process error descriptor differs from the actual renderer default"}
		}
		return nil
	}
	if err := process.SetSourceTextureErrorFormat(want); err != nil {
		return err
	}
	w.rendererIssuer = process
	return nil
}

func (p *GeometryResidency) sourceTextureErrorPixels(source nap.CurrentSourceTextureReference) (*nap.CurrentPixelData, error) {
	process, err := source.SourceTexturePolicyOwner()
	if err != nil {
		return nil, err
	}
	if p.w.rendererIssuer == nil || p.w.rendererIssuer != process {
		return nil, &nap.UnsupportedCurrent{Operation: "missing source texture requires its initialized actual renderer/process default"}
	}
	actual, err := process.SourceTextureErrorFormat()
	if err != nil {
		return nil, err
	}
	if actual != nap.SourceTextureErrorBGR565Format() {
		return nil, &nap.UnsupportedCurrent{Operation: "source error pixels lost the selected renderer default descriptor"}
	}

	pixels, err := source.RendererErrorPixelData(0x80000005)
	if err != nil {
		return nil, err
	}
	if pixels == nil {
		return nil, &nap.UnsupportedCurrent{Operation: "actual source texture error callback returned NULL pixels"}
	}
	return pixels, nil
}
