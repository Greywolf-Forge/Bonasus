//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

func (b *worldLink) SourceTextureReleaseDiagnostics() bool {
	return b != nil && b.diagnostics != nil
}

func (b *worldLink) SourceTextureReleaseTail() (incarnation uint32, ordinal uint64, known bool) {
	if b == nil {
		return 0, 0, false
	}
	tail := b.unitCurrentTail.Load()
	if tail == nil || tail.world == nil || tail.value == nil {
		return 0, 0, false
	}
	frame := tail.value.Frame
	if frame.Incarnation == 0 || frame.Ordinal == 0 || frame.Incarnation != tail.world.unitIncarnation {
		return 0, 0, false
	}
	return frame.Incarnation, frame.Ordinal, true
}
