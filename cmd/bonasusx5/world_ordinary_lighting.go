//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/window"
)

func (b *worldLink) ResetOrdinaryLighting() error {
	if b == nil {
		return errors.New("ordinary-lighting reset lacks its renderer transport")
	}
	request := geometryRequest{operation: resetOrdinaryLightingGeometry, reply: make(chan geometryReply, 1)}
	select {
	case b.geometry <- request:
	case <-b.stop:
		return window.ErrClosed
	}
	return (<-request.reply).err
}

func (b *worldLink) InvalidateOrdinaryLighting() error {
	if b == nil {
		return errors.New("ordinary-lighting invalidation lacks its renderer transport")
	}
	request := geometryRequest{operation: invalidateOrdinaryLightingGeometry, reply: make(chan geometryReply, 1)}
	b.geometry <- request
	return (<-request.reply).err
}

func (r geometryRequest) answerOrdinaryLighting(backend nap.GeometryResidencyBackend) error {
	if r.operation == resetSourceSamplerSRGBGeometry {
		receiver, ok := backend.(interface {
			ResetCurrentSamplerSRGBFromCapabilities(presentation.SourceDeviceCapabilities) error
		})
		if !ok {
			return &nap.UnsupportedCurrent{Operation: "renderer has no reached source-capability sampler reset receiver"}
		}
		return receiver.ResetCurrentSamplerSRGBFromCapabilities(r.sourceCapabilities)
	}
	if r.operation == resetCurrentSamplerSRGBGeometry || r.operation == invalidateCurrentSamplerSRGBGeometry {
		receiver, ok := backend.(interface {
			ResetCurrentSamplerSRGB() error
			InvalidateCurrentSamplerSRGB() error
		})
		if !ok {
			return &nap.UnsupportedCurrent{Operation: "renderer has no reached sampler SRGBTEXTURE state owner"}
		}
		if r.operation == resetCurrentSamplerSRGBGeometry {
			return receiver.ResetCurrentSamplerSRGB()
		}
		return receiver.InvalidateCurrentSamplerSRGB()
	}
	receiver, ok := backend.(interface {
		ResetOrdinaryLighting() error
		InvalidateOrdinaryLighting() error
	})
	if !ok {
		return &nap.UnsupportedCurrent{Operation: "renderer has no reached ordinary-lighting state owner"}
	}
	switch r.operation {
	case resetOrdinaryLightingGeometry:
		return receiver.ResetOrdinaryLighting()
	case invalidateOrdinaryLightingGeometry:
		return receiver.InvalidateOrdinaryLighting()
	default:
		return errors.New("unknown ordinary-lighting transport operation")
	}
}

func (b *worldLink) ResetCurrentSamplerSRGB() error {
	if b == nil {
		return errors.New("sampler SRGBTEXTURE reset lacks its renderer transport")
	}
	request := geometryRequest{operation: resetCurrentSamplerSRGBGeometry, reply: make(chan geometryReply, 1)}
	select {
	case b.geometry <- request:
	case <-b.stop:
		return window.ErrClosed
	}
	return (<-request.reply).err
}

func (b *worldLink) ResetCurrentSamplerSRGBFromCapabilities(observed presentation.SourceDeviceCapabilities) error {
	if b == nil {
		return errors.New("source sampler reset lacks its renderer transport")
	}
	request := geometryRequest{
		operation: resetSourceSamplerSRGBGeometry, sourceCapabilities: observed,
		reply: make(chan geometryReply, 1),
	}
	select {
	case b.geometry <- request:
	case <-b.stop:
		return window.ErrClosed
	}
	return (<-request.reply).err
}

func (b *worldLink) InvalidateCurrentSamplerSRGB() error {
	if b == nil {
		return errors.New("sampler SRGBTEXTURE invalidation lacks its renderer transport")
	}
	request := geometryRequest{operation: invalidateCurrentSamplerSRGBGeometry, reply: make(chan geometryReply, 1)}
	b.geometry <- request
	return (<-request.reply).err
}
