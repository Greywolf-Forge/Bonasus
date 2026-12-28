// SPDX-License-Identifier: MIT
package window

import (
	"fmt"
	"math"
	"slices"

	"bonasusx5/internal/nap"
)

const sourceTextureRendererBGR565 uint32 = 1
const godotSourceTextureRGB565 int32 = 7

func currentSourceTextureErrorUpload(value nap.NIFPixelData) (currentSourceTextureUpload, error) {
	unsupported := func(reason string) (currentSourceTextureUpload, error) {
		return currentSourceTextureUpload{}, &nap.UnsupportedCurrent{Operation: "source error texture: " + reason}
	}
	channels := [4]nap.NIFPixelChannel{
		{Type: 2, Convention: 0, Bits: 5, Signed: true},
		{Type: 1, Convention: 0, Bits: 6, Signed: true},
		{Type: 0, Convention: 0, Bits: 5, Signed: true},
		{Type: 19, Convention: 5, Signed: true},
	}
	if value.Format != 0 || value.BitsPerPixel != 16 || value.BytesPerPixel != 2 ||
		value.Flags != 1 || value.Tiling != 0 || value.RendererHint != math.MaxUint32 ||
		value.ExtraData != sourceTextureRendererBGR565 || value.Channels != channels ||
		value.Masks != ([4]uint32{}) || value.FastCompare != ([8]byte{}) {
		return unsupported("requires the selected RGB565 descriptor from catalog 1")
	}
	if value.Palette != -1 || value.Faces != 1 || len(value.MipMaps) != 1 {
		return unsupported("requires one physical face/mip and no palette")
	}
	mip := value.MipMaps[0]
	size := uint64(mip.Width) * uint64(mip.Height) * 2
	if mip.Width == 0 || mip.Height == 0 || mip.Offset != 0 || size > math.MaxUint32 ||
		size != uint64(value.BytesPerFace) || size != uint64(len(value.Pixels)) {
		return currentSourceTextureUpload{}, fmt.Errorf("source error texture storage differs from its physical extent")
	}

	return currentSourceTextureUpload{payload: slices.Clone(value.Pixels),
		width: mip.Width, height: mip.Height, levels: 1,
		rendererFormat: sourceTextureRendererBGR565, nativeFormat: godotSourceTextureRGB565}, nil
}
