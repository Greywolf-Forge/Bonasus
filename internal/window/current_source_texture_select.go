// SPDX-License-Identifier: MIT
package window

import (
	"math"

	"bonasusx5/internal/nap"
)

type sourcePixelLayout struct {
	format, bits uint32
	channels     [4]nap.NIFPixelChannel
}

func sourceColor(kind uint32, bits uint8) nap.NIFPixelChannel {
	return nap.NIFPixelChannel{Type: kind, Bits: bits, Signed: true}
}

var (
	sourceNoChannel    = nap.NIFPixelChannel{Type: 19, Convention: 5, Signed: true}
	sourceIndexChannel = nap.NIFPixelChannel{Type: 16, Convention: 3, Bits: 8, Signed: true}
	sourceBlockChannel = nap.NIFPixelChannel{Type: 4, Convention: 4, Signed: true}

	sourceLayoutP8       = sourcePixelLayout{2, 8, [4]nap.NIFPixelChannel{sourceIndexChannel, sourceNoChannel, sourceNoChannel, sourceNoChannel}}
	sourceLayoutP8Alpha  = sourcePixelLayout{3, 8, sourceLayoutP8.channels}
	sourceLayoutRGBA32   = sourcePixelLayout{1, 32, [4]nap.NIFPixelChannel{sourceColor(0, 8), sourceColor(1, 8), sourceColor(2, 8), sourceColor(3, 8)}}
	sourceLayoutRGB24    = sourcePixelLayout{0, 24, [4]nap.NIFPixelChannel{sourceColor(0, 8), sourceColor(1, 8), sourceColor(2, 8), sourceNoChannel}}
	sourceLayoutRGBA5551 = sourcePixelLayout{1, 16, [4]nap.NIFPixelChannel{sourceColor(0, 5), sourceColor(1, 5), sourceColor(2, 5), sourceColor(3, 1)}}
	sourceLayoutBGRA5551 = sourcePixelLayout{1, 16, [4]nap.NIFPixelChannel{sourceColor(2, 5), sourceColor(1, 5), sourceColor(0, 5), sourceColor(3, 1)}}
	sourceLayoutBGRA32   = sourcePixelLayout{1, 32, [4]nap.NIFPixelChannel{sourceColor(2, 8), sourceColor(1, 8), sourceColor(0, 8), sourceColor(3, 8)}}
	sourceLayoutDXT1     = sourcePixelLayout{4, 0, [4]nap.NIFPixelChannel{sourceBlockChannel, sourceNoChannel, sourceNoChannel, sourceNoChannel}}
	sourceLayoutDXT3     = sourcePixelLayout{5, 0, sourceLayoutDXT1.channels}
	sourceLayoutDXT5     = sourcePixelLayout{6, 0, sourceLayoutDXT1.channels}
	sourceLayouts        = [...]*sourcePixelLayout{&sourceLayoutP8, &sourceLayoutP8Alpha, &sourceLayoutRGBA32, &sourceLayoutRGB24, &sourceLayoutRGBA5551, &sourceLayoutBGRA5551, &sourceLayoutBGRA32, &sourceLayoutDXT1, &sourceLayoutDXT3, &sourceLayoutDXT5}
)

const (
	sourceTextureRendererRGB555   uint32 = 0
	sourceTextureRendererRGB32    uint32 = 2
	sourceTextureRendererBGRA5551 uint32 = 3
	sourceTextureRendererBGRA4444 uint32 = 4
	sourceTextureRendererBGRA32   uint32 = 5
	sourceTextureRendererDXT1     uint32 = 8
	sourceTextureRendererDXT3     uint32 = 9
	sourceTextureRendererDXT5     uint32 = 10
	sourceTextureRendererV8U8     uint32 = 11
	sourceTextureRendererX8L8V8U8 uint32 = 13
)

const (
	godotSourceTextureRGBA8 int32 = 5
	godotSourceTextureDXT1  int32 = 17
	godotSourceTextureDXT3  int32 = 18
	godotSourceTextureDXT5  int32 = 19
)

func sourceTextureLayout(v nap.NIFPixelData) (*sourcePixelLayout, error) {
	if v.Flags == 1 && v.Tiling == 0 && v.RendererHint == math.MaxUint32 && v.ExtraData == 0 &&
		v.Masks == ([4]uint32{}) && v.FastCompare == ([8]byte{}) {
		for _, layout := range sourceLayouts {
			if v.Format == layout.format && v.BitsPerPixel == layout.bits &&
				v.BytesPerPixel == layout.bits/8 && v.Channels == layout.channels {
				return layout, nil
			}
		}
	}
	return nil, &nap.UnsupportedCurrent{Operation: "source texture upload: physical pixel header is outside the reached descriptors"}
}

func (l *sourcePixelLayout) compressed() bool { return l.format >= 4 && l.format <= 6 }

func (l *sourcePixelLayout) convertsTo(catalog uint32) bool {
	switch catalog {
	case sourceTextureRendererDXT1:
		return l == &sourceLayoutDXT1
	case sourceTextureRendererDXT3:
		return l == &sourceLayoutDXT3
	case sourceTextureRendererDXT5:
		return l == &sourceLayoutDXT5
	}
	switch l {
	case &sourceLayoutRGBA5551, &sourceLayoutBGRA5551:
		return catalog == sourceTextureRendererBGRA5551
	case &sourceLayoutBGRA32:
		return catalog == sourceTextureRendererBGRA32
	case &sourceLayoutP8, &sourceLayoutP8Alpha:
		return catalog != sourceTextureRendererV8U8 && catalog != sourceTextureRendererX8L8V8U8
	}
	return true
}

func currentSourceTextureCatalog(l *sourcePixelLayout, p nap.SourceTexturePreferences) (uint32, error) {
	if p.PixelLayout > 6 || p.AlphaFormat > 3 {
		return 0, &nap.UnsupportedCurrent{Operation: "source texture selection: unqualified PixelLayout or AlphaFormat enum"}
	}
	const (
		rgb555, rgb565, rgb32  = sourceTextureRendererRGB555, sourceTextureRendererBGR565, sourceTextureRendererRGB32
		alpha1, alpha4, alpha8 = sourceTextureRendererBGRA5551, sourceTextureRendererBGRA4444, sourceTextureRendererBGRA32
		dxt1, dxt3, dxt5       = sourceTextureRendererDXT1, sourceTextureRendererDXT3, sourceTextureRendererDXT5
	)
	high, packed, binary := p.PixelLayout == 1, p.PixelLayout == 3, p.AlphaFormat == 1
	var buffer [8]uint32
	order := buffer[:0]
	switch {
	case p.PixelLayout == 4:
		if l.format == 1 {
			order = append(order, sourceTextureRendererX8L8V8U8, sourceTextureRendererV8U8)
		} else {
			order = append(order, sourceTextureRendererV8U8, sourceTextureRendererX8L8V8U8)
		}
	case l.format == 0 || l.format == 2:
		if packed {
			order = append(order, dxt1, dxt3, dxt5)
		}
		if high {
			order = append(order, rgb565, rgb555, rgb32, alpha8)
		} else {
			order = append(order, rgb32, alpha8, rgb565, rgb555)
		}
		order = append(order, alpha1, alpha4)
	default:
		if l.compressed() && !high && p.PixelLayout != 2 {
			order = append(order, dxt1+l.format-4)
		}
		if packed && binary {
			order = append(order, dxt1, dxt3, dxt5)
		} else if packed {
			order = append(order, dxt3, dxt5, dxt1)
		}
		switch {
		case high && binary:
			order = append(order, alpha1, alpha4, alpha8)
		case high:
			order = append(order, alpha4, alpha8, alpha1)
		case binary:
			order = append(order, alpha8, alpha1, alpha4)
		default:
			order = append(order, alpha8, alpha4, alpha1)
		}
	}
	for _, catalog := range order {
		if l.convertsTo(catalog) {
			return catalog, nil
		}
	}

	return 0, &nap.UnsupportedCurrent{Operation: "source texture selection: no catalog candidate accepts this physical pixel header"}
}

func currentSourceTextureMipPolicy(mode uint32, readDefaultMips func() (bool, error)) (bool, error) {
	switch mode {
	case 0:
		return false, nil
	case 1:
		return true, nil
	case 2:
		if readDefaultMips == nil {
			return false, &nap.UnsupportedCurrent{Operation: "source mip policy: DEFAULT2 requires an initialized process setting"}
		}
		return readDefaultMips()
	default:
		return false, &nap.UnsupportedCurrent{Operation: "source mip policy: unqualified MipMapFormat enum"}
	}
}
