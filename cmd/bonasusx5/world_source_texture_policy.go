//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (b *worldLink) BindSourceTexturePolicy(owner *nap.EffectIssuer) (func(), error) {
	if b == nil || owner == nil || b.sourceTexturePolicy != nil {
		return nil, errors.New("source texture policy requires one borrowed graphics process")
	}
	out := b.sourceTextureRequest(sourceTextureRequest{operation: initializeSourceTextureErrors, process: owner})
	if out.err != nil {
		return nil, out.err
	}
	b.sourceTexturePolicy = owner
	bound := true
	return func() {
		if bound {
			b.sourceTexturePolicy = nil
			bound = false
		}
	}, nil
}

func (b *worldLink) SourceTexturePreloadEnabled() (bool, error) {
	if b == nil || b.sourceTexturePolicy == nil {
		return false, &nap.UnsupportedCurrent{Operation: "source texture preload lacks its bound graphics process"}
	}
	return b.sourceTexturePolicy.SourceTexturePreloadEnabled()
}

func (b *worldLink) SourceTextureDropPixelsEnabled() (bool, error) {
	if b == nil || b.sourceTexturePolicy == nil {
		return false, &nap.UnsupportedCurrent{Operation: "source texture pixel-drop lacks its bound graphics process"}
	}
	return b.sourceTexturePolicy.SourceTextureDropPixelsEnabled()
}

func (b *worldLink) SourceTexturePaletteKey(filename string) (string, error) {
	if b == nil || b.sourceTexturePolicy == nil {
		return "", &nap.UnsupportedCurrent{Operation: "source texture palette-key lacks its bound graphics process"}
	}
	return b.sourceTexturePolicy.SourceTexturePaletteKey(filename)
}
