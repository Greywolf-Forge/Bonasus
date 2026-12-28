//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"errors"
	"math"
)

func renderedImagePreferenceCandidate(prefs nap.SourceTexturePreferences) (uint32, error) {
	if prefs.MipMapFormat != 2 || (prefs.PixelLayout != 2 && prefs.PixelLayout != 6) ||
		(prefs.AlphaFormat != 2 && prefs.AlphaFormat != 3) || (prefs.PixelLayout == 6 && prefs.AlphaFormat != 3) {
		return 0, &nap.UnsupportedCurrent{Operation: "render target preferences must be 2/3/2, 2/2/2 or 6/3/2"}
	}
	var slots []uint8
	if prefs.AlphaFormat == 2 {
		slots = []uint8{5, 4}
	} else {
		slots = []uint8{2, 5, 1, 0, 3, 4}
	}
	for _, slot := range slots {
		if slot == 5 {
			return 21, nil
		}
	}
	return 0, errors.New("rendered source selector reached no implemented descriptor")
}

func (p *GeometryResidency) CreateCurrentRenderedTexture(process *nap.EffectIssuer, width, height uint32,
	prefs nap.SourceTexturePreferences) (nap.CurrentRenderedTextureReference, error) {
	reply, err := p.dispatchPrivateSceneImage(PrivateSceneImageCall{
		pool: p, kind: privateImageCreateTexture, process: process,
		width: width, height: height, preferences: prefs,
	})
	return reply.Texture, err
}

func (p *GeometryResidency) createCurrentRenderedTextureOnOwner(process *nap.EffectIssuer, width, height uint32,
	prefs nap.SourceTexturePreferences) (nap.CurrentRenderedTextureReference, error) {
	var zero nap.CurrentRenderedTextureReference
	if err := p.check(); err != nil {
		return zero, err
	}
	if process == nil {
		return zero, errors.New("rendered factory requires the actual process")
	}
	if p.w.rendererIssuer != nil && p.w.rendererIssuer != process {
		return zero, errors.New("rendered process differs from the actual Window process")
	}
	if width == 0 || height == 0 || width > math.MaxInt32 || height > math.MaxInt32 {
		return zero, &nap.UnsupportedCurrent{Operation: "render target dimensions must be positive"}
	}

	if width&(width-1) != 0 || height&(height-1) != 0 {
		limit, err := p.w.privateImageNPOTLimit()
		if err != nil {
			return zero, err
		}
		if width > limit || height > limit {
			return zero, &nap.UnsupportedCurrent{Operation: "non-power-of-two render target exceeds the active 2D texture limit"}
		}
	}
	selected, err := renderedImagePreferenceCandidate(prefs)
	if err != nil {
		return zero, err
	}
	identity, err := p.w.RendererIdentity()
	if err != nil {
		return zero, err
	}
	if identity.Backend != RendererCompatibility && identity.Backend != RendererForwardPlus {
		return zero, &nap.UnsupportedCurrent{Operation: "rendered image requires GL/RD source output receiver"}
	}
	format, err := p.w.privateImageNativeFormat()
	if err != nil {
		return zero, err
	}
	if format != godotSourceTextureRGBA8 {
		return zero, &nap.UnsupportedCurrent{Operation: "source A8 descriptor has no matching public native RGBA8 storage"}
	}
	ref, err := process.NewCurrentRenderedTexture()
	if err != nil {
		return ref, err
	}
	if err = ref.SetPreferences(prefs); err != nil {
		return ref, err
	}
	buffer := nap.NewCurrent2DBuffer(width, height)
	if err = ref.SetBuffer(buffer); err != nil {
		return ref, err
	}
	native, nativeErr := p.w.privateImageNativeCreate(width, height, format)
	if native == nil {
		if nativeErr != nil {
			return ref, nativeErr
		}
		if err = ref.DeleteUnowned(); err != nil {
			return ref, err
		}
		return zero, nil
	}
	image := &residentRenderedImage{pool: p, texture: ref, native: native, width: width, height: height,
		nativeFormat: format, rendererFormat: selected, gpuReferences: 1}

	image.storageReady.Store(nativeErr == nil)
	data := &renderedImagePayload{image: image, texture: ref}
	image.payload = data
	p.renderedImages = append(p.renderedImages, image)
	if err = ref.SetRendererData(data); err != nil {
		return ref, errors.Join(nativeErr, err)
	}
	if nativeErr != nil {
		return ref, nativeErr
	}

	if err = image.retainGPU(); err != nil {
		return ref, err
	}
	if err = image.retainGPU(); err != nil {
		return ref, err
	}
	dataBuffer := &renderedBufferData{pool: p, texture: image, surface: image}
	image.buffer = dataBuffer
	if err = buffer.SetRendererData(dataBuffer); err != nil {
		return ref, err
	}
	return ref, nil
}

var _ presentation.PrivateSceneImageRenderer = (*GeometryResidency)(nil)
