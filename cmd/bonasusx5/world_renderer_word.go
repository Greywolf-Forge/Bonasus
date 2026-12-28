//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

func (b *worldLink) SetRendererWord3E4(value uint32) error {
	return b.geometryRequest(geometryRequest{operation: rendererWordGeometry, word: value}).err
}
