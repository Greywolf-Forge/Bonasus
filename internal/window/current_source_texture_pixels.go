// SPDX-License-Identifier: MIT
package window

import (
	"fmt"
	"math"
	"slices"

	"bonasusx5/internal/nap"
)

func currentSourceTextureRGBALayout(v nap.NIFPixelData) (bool, uint32, uint32, error) {
	unsupported := func(reason string) (bool, uint32, uint32, error) {
		return false, 0, 0, &nap.UnsupportedCurrent{Operation: "source texture upload: " + reason}
	}
	bgraChannels := [4]nap.NIFPixelChannel{
		{Type: 2, Convention: 0, Bits: 8, Signed: true},
		{Type: 1, Convention: 0, Bits: 8, Signed: true},
		{Type: 0, Convention: 0, Bits: 8, Signed: true},
		{Type: 3, Convention: 0, Bits: 8, Signed: true},
	}
	rgbaChannels := bgraChannels
	rgbaChannels[0].Type, rgbaChannels[2].Type = 0, 2
	bgra := v.Channels == bgraChannels
	if v.Format != 1 || v.BitsPerPixel != 32 || v.BytesPerPixel != 4 ||
		v.Flags != 1 || v.Tiling != 0 || v.RendererHint != math.MaxUint32 ||
		v.ExtraData != 0 || (!bgra && v.Channels != rgbaChannels) ||
		v.Masks != ([4]uint32{}) || v.FastCompare != ([8]byte{}) {
		return unsupported("requires a BGRA32 or RGBA32 channel descriptor")
	}
	if v.Palette != -1 || v.Faces != 1 || len(v.MipMaps) != 1 {
		return unsupported("requires one actual face, one mip and no palette")
	}
	m := v.MipMaps[0]
	texels := uint64(m.Width) * uint64(m.Height)
	if texels > math.MaxUint32/4 {
		return false, 0, 0, fmt.Errorf("source texture storage exceeds its physical DWORD byte count")
	}
	size := texels * 4
	if m.Width == 0 || m.Height == 0 || m.Offset != 0 || size > math.MaxUint32 ||
		size != uint64(v.BytesPerFace) {
		return false, 0, 0, fmt.Errorf("source texture storage does not match its actual mip dimensions")
	}
	return bgra, m.Width, m.Height, nil
}

func currentSourceTexturePaletteMatches(a, b *nap.CurrentPixelPaletteObservation) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil || !a.SamePalette(b) || a.Revision() != b.Revision() {
		return false
	}
	return currentSourceTexturePaletteValuesEqual(a.Value(), b.Value())
}

func currentSourceTexturePaletteValuesEqual(a, b nap.NIFPixelPalette) bool {
	return a.HasAlpha == b.HasAlpha && slices.Equal(a.Entries, b.Entries)
}
