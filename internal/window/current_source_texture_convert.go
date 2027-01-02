// SPDX-License-Identifier: MIT
package window

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/bits"
	"slices"

	"bonasusx5/internal/nap"
)

type currentSourceTextureUpload struct {
	payload        []byte
	width, height  uint32
	levels         uint32
	fourCC         string
	rendererFormat uint32
	nativeFormat   int32
	separate       []currentSourceTextureLevel
}

type currentSourceTextureLevel struct {
	payload       []byte
	width, height uint32
	levels        uint32
}

func (u currentSourceTextureUpload) nativeLevels() []currentSourceTextureLevel {
	if len(u.separate) != 0 {
		return u.separate
	}
	return []currentSourceTextureLevel{{u.payload, u.width, u.height, u.levels}}
}

func (u currentSourceTextureUpload) bump() bool { return sourceTextureBumpFormat(u.rendererFormat) }

func sourceTextureBumpFormat(format uint32) bool {
	return format == sourceTextureRendererV8U8 || format == sourceTextureRendererX8L8V8U8
}

func currentSourceTextureUploadPlan(v nap.NIFPixelData, preferences nap.SourceTexturePreferences) (currentSourceTextureUpload, error) {
	return currentSourceTextureUploadPlanWithDefaultMips(v, preferences, nil)
}

func currentSourceTextureUploadPlanWithDefaultMips(v nap.NIFPixelData, preferences nap.SourceTexturePreferences, readDefaultMips func() (bool, error)) (currentSourceTextureUpload, error) {
	return currentSourceTextureUploadPlanWithPalette(v, preferences, nil, readDefaultMips)
}

func currentSourceTextureUploadPlanWithPalette(v nap.NIFPixelData, preferences nap.SourceTexturePreferences, palette *nap.CurrentPixelPaletteObservation, readDefaultMips func() (bool, error)) (currentSourceTextureUpload, error) {
	return currentSourceTextureConvert(v, preferences, sourcePaletteEntries(palette), readDefaultMips)
}

func sourcePaletteEntries(palette *nap.CurrentPixelPaletteObservation) *nap.NIFPixelPalette {
	if palette == nil {
		return nil
	}
	value := palette.Value()
	return &value
}

func currentSourceTextureConvert(v nap.NIFPixelData, preferences nap.SourceTexturePreferences, palette *nap.NIFPixelPalette, readDefaultMips func() (bool, error)) (currentSourceTextureUpload, error) {
	return convertSourcePixels(v, preferences, palette, false, readDefaultMips)
}

func convertSourcePixels(v nap.NIFPixelData, preferences nap.SourceTexturePreferences, palette *nap.NIFPixelPalette, writable bool, readDefaultMips func() (bool, error)) (currentSourceTextureUpload, error) {
	var none currentSourceTextureUpload

	if v.Faces == 6 && uint64(v.BytesPerFace)*6 == uint64(len(v.Pixels)) && len(v.MipMaps) > 0 && v.MipMaps[0].Width == v.MipMaps[0].Height {
		v.Faces = 1
		v.Pixels = v.Pixels[:v.BytesPerFace:v.BytesPerFace]
	}
	layout, err := sourceTextureLayout(v)
	if err != nil {
		return none, err
	}
	catalog, err := currentSourceTextureCatalog(layout, preferences)
	if err != nil {
		return none, err
	}
	if err := layout.checkExtent(v); err != nil {
		return none, err
	}
	if layout.format == 2 || layout.format == 3 {
		if err := checkSourcePalette(v.Pixels, palette); err != nil {
			return none, err
		}
	}
	useMips, err := currentSourceTextureMipPolicy(preferences.MipMapFormat, readDefaultMips)
	if err != nil {
		return none, err
	}
	mips, first := v.MipMaps, v.MipMaps[0]
	upload := currentSourceTextureUpload{width: first.Width, height: first.Height, levels: uint32(len(mips)),
		rendererFormat: catalog, nativeFormat: godotSourceTextureRGBA8}
	if catalog >= sourceTextureRendererDXT1 && catalog <= sourceTextureRendererDXT5 {
		block := catalog - sourceTextureRendererDXT1
		upload.nativeFormat = godotSourceTextureDXT1 + int32(block)
		upload.fourCC = [...]string{"DXT1", "DXT3", "DXT5"}[block]
		upload.payload = slices.Clone(v.Pixels)
		upload.splitPartialChain()
		return upload, nil
	}
	if useMips && len(mips) == 1 && layout.generatesMips() && powerOfTwo(first.Width) && powerOfTwo(first.Height) {
		upload.payload, upload.levels, err = currentSourceTextureMipStorage(first.Width, first.Height, true)
		if err != nil {
			return none, err
		}
		layout.expand(upload.payload, v, palette)
		currentSourceTextureFillMips(upload.payload, first.Width, first.Height, upload.levels)
	} else {
		size := 0
		for _, mip := range mips {
			size += int(mip.Width) * int(mip.Height) * 4
		}
		if writable && (layout == &sourceLayoutBGRA32 || layout == &sourceLayoutRGBA32) && len(v.Pixels) == size {
			upload.payload = v.Pixels
		} else {
			upload.payload = make([]byte, size)
		}
		layout.expand(upload.payload, v, palette)
	}
	if upload.bump() {
		upload.payload = currentSourceTextureBump(upload)
	} else {
		quantizeSourceTexture(upload.payload, catalog)
	}
	upload.splitPartialChain()
	return upload, nil
}

func (l *sourcePixelLayout) checkExtent(v nap.NIFPixelData) error {
	unsupported := func(reason string) error {
		return &nap.UnsupportedCurrent{Operation: "source texture upload: " + reason}
	}
	if v.Faces != 1 || len(v.MipMaps) == 0 || (v.Palette != -1 && l.format != 2 && l.format != 3) {
		return unsupported("requires one actual face, authored mip headers and only an indexed palette")
	}
	first := v.MipMaps[0]
	if first.Width == 0 || first.Height == 0 {
		return unsupported("requires positive dimensions")
	}
	if len(v.MipMaps) > bits.Len32(max(first.Width, first.Height)) {
		return unsupported("authored mip count exceeds the full chain")
	}
	block := uint64(16)
	if l.format == 4 {
		block = 8
	}
	width, height, offset := first.Width, first.Height, uint64(0)
	for _, mip := range v.MipMaps {
		if mip.Width != width || mip.Height != height || uint64(mip.Offset) != offset {
			return fmt.Errorf("source texture mip header differs from its physical extent")
		}
		units, stride := uint64(width)*uint64(height), uint64(l.bits/8)
		if l.compressed() {
			units, stride = ((uint64(width)+3)/4)*((uint64(height)+3)/4), block
		}
		if units > math.MaxUint32/stride || offset > math.MaxUint32-units*stride ||
			uint64(width)*uint64(height) > uint64(^uint(0)>>1)/8 {
			return fmt.Errorf("source texture storage exceeds its physical DWORD face extent")
		}
		offset += units * stride
		width, height = max(1, width/2), max(1, height/2)
	}
	if offset != uint64(v.BytesPerFace) || offset != uint64(len(v.Pixels)) {
		return fmt.Errorf("source texture storage differs from its physical mip extents")
	}
	return nil
}

func checkSourcePalette(pixels []byte, palette *nap.NIFPixelPalette) error {
	if palette == nil {
		return &nap.UnsupportedCurrent{Operation: "source texture upload: P8 requires its observed physical palette"}
	}
	if len(palette.Entries) == 0 || len(palette.Entries) > 256 {
		return &nap.UnsupportedCurrent{Operation: "source texture upload: requires observed palette entries within the byte index range"}
	}
	for _, index := range pixels {
		if int(index) >= len(palette.Entries) {
			return &nap.UnsupportedCurrent{Operation: "source texture upload: source index reaches an unobserved palette entry"}
		}
	}
	return nil
}

func (l *sourcePixelLayout) generatesMips() bool {
	return l != &sourceLayoutBGRA32 && l != &sourceLayoutRGBA5551 && l != &sourceLayoutBGRA5551
}

func (l *sourcePixelLayout) expand(rgba []byte, v nap.NIFPixelData, palette *nap.NIFPixelPalette) {
	switch l {
	case &sourceLayoutRGBA32:
		copy(rgba, v.Pixels)
	case &sourceLayoutBGRA32:
		copy(rgba, v.Pixels)
		for i := 0; i < len(v.Pixels); i += 4 {
			rgba[i], rgba[i+2] = rgba[i+2], rgba[i]
		}
	case &sourceLayoutRGB24:
		for src, dst := 0, 0; src < len(v.Pixels); src, dst = src+3, dst+4 {
			copy(rgba[dst:dst+3], v.Pixels[src:src+3])
			rgba[dst+3] = 255
		}
	case &sourceLayoutRGBA5551, &sourceLayoutBGRA5551:
		for i := 0; i < len(v.Pixels); i += 2 {
			x := binary.LittleEndian.Uint16(v.Pixels[i:])
			red, blue := byte(x&31), byte(x>>10&31)
			if l == &sourceLayoutBGRA5551 {
				red, blue = blue, red
			}
			rgba[2*i], rgba[2*i+1], rgba[2*i+2], rgba[2*i+3] = red<<3, byte(x>>5&31)<<3, blue<<3, byte(x>>15)<<7
		}
	case &sourceLayoutP8, &sourceLayoutP8Alpha:
		var lookup [256][4]byte
		for i, entry := range palette.Entries {
			lookup[i] = [4]byte{entry[0], entry[1], entry[2], 255}
			if l == &sourceLayoutP8Alpha {
				lookup[i][3] = entry[3]
			}
		}
		for i, index := range v.Pixels {
			copy(rgba[i*4:i*4+4], lookup[index][:])
		}
	default:
		unpackSourceBlocks(rgba, l, v)
	}
}

func quantizeSourceTexture(rgba []byte, catalog uint32) {
	var depth [4]uint8
	switch catalog {
	case sourceTextureRendererRGB555:
		depth = [4]uint8{5, 5, 5, 0}
	case sourceTextureRendererBGR565:
		depth = [4]uint8{5, 6, 5, 0}
	case sourceTextureRendererBGRA5551:
		depth = [4]uint8{5, 5, 5, 1}
	case sourceTextureRendererBGRA4444:
		depth = [4]uint8{4, 4, 4, 4}
	default:
		return
	}
	var table [4][256]byte
	for channel, bits := range depth {
		for value := range 256 {
			table[channel][value] = 255
			if bits != 0 {
				limit := 1<<bits - 1
				table[channel][value] = byte((value>>(8-bits)*255 + limit/2) / limit)
			}
		}
	}
	for i := 0; i < len(rgba); i += 4 {
		for channel := range 4 {
			rgba[i+channel] = table[channel][rgba[i+channel]]
		}
	}
}

func currentSourceTextureBump(u currentSourceTextureUpload) []byte {
	rgba, out := u.payload, make([]byte, len(u.payload))
	offset := 0
	for width, height := int(u.width), int(u.height); offset < len(rgba); width, height = max(1, width/2), max(1, height/2) {
		level := rgba[offset : offset+width*height*4]
		at := func(x, y int) byte { return level[(y*width+x)*4] }
		slope := func(x, y, dx, dy int) byte { return at(x+dx, y+dy) - at(x, y) + 128 }
		for y := range height {
			for x := range width {
				to := out[offset+(y*width+x)*4:]
				to[0], to[1], to[2], to[3] = 128, 128, 255, 255
				if x+1 < width {
					to[0] = slope(x, y, 1, 0)
				} else if width > 1 {
					to[0] = slope(x-1, y, 1, 0)
				}
				if y+1 < height {
					to[1] = slope(x, y, 0, 1)
				} else if height > 1 {
					to[1] = slope(x, y-1, 0, 1)
				}
				if u.rendererFormat == sourceTextureRendererX8L8V8U8 {
					to[2] = level[(y*width+x)*4+3]
				}
			}
		}
		offset += width * height * 4
	}
	return out
}

func powerOfTwo(n uint32) bool { return n != 0 && n&(n-1) == 0 }

func (u *currentSourceTextureUpload) splitPartialChain() {
	if u.levels == 1 || int(u.levels) == bits.Len32(max(u.width, u.height)) {
		return
	}
	offset, width, height := 0, u.width, u.height
	for range u.levels {
		size := int(width) * int(height) * 4
		if u.nativeFormat != godotSourceTextureRGBA8 {
			size = int((width+3)/4) * int((height+3)/4) * 16
			if u.nativeFormat == godotSourceTextureDXT1 {
				size /= 2
			}
		}
		end := offset + size
		u.separate = append(u.separate, currentSourceTextureLevel{u.payload[offset:end:end], width, height, 1})
		offset = end
		width, height = max(1, width/2), max(1, height/2)
	}
}

func currentSourceTextureMipStorage(width, height uint32, useMips bool) ([]byte, uint32, error) {
	levels := uint32(1)
	if useMips {
		levels = uint32(bits.Len32(max(width, height)))
	}
	var total uint64
	for width, height, level := width, height, uint32(0); level < levels; level++ {
		size := uint64(width) * uint64(height) * 4
		if size > math.MaxUint32 || total > math.MaxUint32-size {
			return nil, 0, fmt.Errorf("source native chain exceeds its DWORD byte extent")
		}
		total += size
		width, height = max(1, width/2), max(1, height/2)
	}
	if total > uint64(^uint(0)>>1) {
		return nil, 0, fmt.Errorf("source native chain exceeds the addressable byte extent")
	}
	return make([]byte, int(total)), levels, nil
}

func currentSourceTextureFillMips(rgba []byte, width, height, levels uint32) {

	previousWidth, previousHeight := width, height
	previousOffset, offset := 0, int(uint64(width)*uint64(height)*4)
	for level := uint32(1); level < levels; level++ {
		width, height := max(1, previousWidth/2), max(1, previousHeight/2)
		for y := uint32(0); y < height; y++ {
			for x := uint32(0); x < width; x++ {
				src := previousOffset + int((2*y*previousWidth+2*x)*4)
				dst := offset + int((y*width+x)*4)
				for channel := 0; channel < 4; channel++ {
					sum := uint32(rgba[src+channel]) + uint32(rgba[src+4+channel])
					if previousWidth == 1 || previousHeight == 1 {
						rgba[dst+channel] = byte(sum >> 1)
					} else {
						row := src + int(previousWidth*4)
						sum += uint32(rgba[row+channel]) + uint32(rgba[row+4+channel])
						rgba[dst+channel] = byte(sum >> 2)
					}
				}
			}
		}
		previousOffset, offset = offset, offset+int(uint64(width)*uint64(height)*4)
		previousWidth, previousHeight = width, height
	}
}

func unpackSourceBlocks(out []byte, l *sourcePixelLayout, v nap.NIFPixelData) {
	data := v.Pixels
	for _, mip := range v.MipMaps {
		width, height := int(mip.Width), int(mip.Height)
		for by := 0; by < height; by += 4 {
			for bx := 0; bx < width; bx += 4 {
				var texels [16][4]byte
				if l != &sourceLayoutDXT1 {
					alpha := sourceBlockAlpha(l, data)
					for i := range texels {
						texels[i][3] = alpha[i]
					}
					data = data[8:]
				}
				colors := sourceBlockColors(data, l == &sourceLayoutDXT1)
				selectors := binary.LittleEndian.Uint32(data[4:])
				data = data[8:]
				for i := range texels {
					color := colors[selectors>>(2*i)&3]
					copy(texels[i][:3], color[:3])
					if l == &sourceLayoutDXT1 {
						texels[i][3] = color[3]
					}
					if x, y := bx+i%4, by+i/4; x < width && y < height {
						copy(out[(y*width+x)*4:], texels[i][:])
					}
				}
			}
		}
		out = out[width*height*4:]
	}
}

func sourceBlockColors(block []byte, punch bool) [4][4]byte {
	first, second := binary.LittleEndian.Uint16(block), binary.LittleEndian.Uint16(block[2:])
	end := func(c uint16) [4]byte {
		return [4]byte{byte(c>>8) & 0xf8, byte(c>>3) & 0xfe, byte(c << 3), 255}
	}
	colors := [4][4]byte{end(first), end(second), {3: 255}, {3: 255}}
	for c := range 3 {
		a, b := uint32(colors[0][c]), uint32(colors[1][c])
		colors[2][c], colors[3][c] = byte((2*a+b)/3), byte((a+2*b)/3)
		if punch && first <= second {
			colors[2][c], colors[3][c] = byte((a+b)/2), byte((a+b)/2)
		}
	}
	if punch && first <= second {
		colors[3][3] = 0
	}
	return colors
}

func sourceBlockAlpha(l *sourcePixelLayout, block []byte) (alpha [16]byte) {
	if l == &sourceLayoutDXT3 {
		for i := range alpha {
			alpha[i] = block[i/2] >> (4 * (i % 2)) & 15 * 17
		}
		return alpha
	}
	a, b := uint32(block[0]), uint32(block[1])
	ramp := [8]byte{block[0], block[1], 6: 0, 7: 255}
	if a > b {
		for i := uint32(1); i < 7; i++ {
			ramp[i+1] = byte(((7-i)*a + i*b) / 7)
		}
	} else {
		for i := uint32(1); i < 5; i++ {
			ramp[i+1] = byte(((5-i)*a + i*b) / 5)
		}
	}
	selectors := uint64(binary.LittleEndian.Uint32(block[2:])) | uint64(binary.LittleEndian.Uint16(block[6:]))<<32
	for i := range alpha {
		alpha[i] = ramp[selectors>>(3*i)&7]
	}
	return alpha
}
