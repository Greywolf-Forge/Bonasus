// SPDX-License-Identifier: MIT
package nap

var currentLegacyPixelDescriptors = map[CurrentPixelDataDescriptor][17]uint32{
	currentPixelBGR565:        {0x00001001, 0x00000000, 0x00000000, 0xffffffff, 0x00000000, 0x00000002, 0x00000000, 0x00000105, 0x00000001, 0x00000000, 0x00000106, 0x00000000, 0x00000000, 0x00000105, 0x00000013, 0x00000005, 0x00000100},
	currentPixelRGB24:         {0x00001801, 0x00000000, 0x00000000, 0xffffffff, 0x00000000, 0x00000000, 0x00000000, 0x00000108, 0x00000001, 0x00000000, 0x00000108, 0x00000002, 0x00000000, 0x00000108, 0x00000013, 0x00000005, 0x00000100},
	currentPixelBGR24:         {0x00001801, 0x00000000, 0x00000000, 0xffffffff, 0x00000000, 0x00000002, 0x00000000, 0x00000108, 0x00000001, 0x00000000, 0x00000108, 0x00000000, 0x00000000, 0x00000108, 0x00000013, 0x00000005, 0x00000100},
	currentPixelRGBA5551:      {0x00001001, 0x00000001, 0x00000000, 0xffffffff, 0x00000000, 0x00000000, 0x00000000, 0x00000105, 0x00000001, 0x00000000, 0x00000105, 0x00000002, 0x00000000, 0x00000105, 0x00000003, 0x00000000, 0x00000101},
	currentPixelBGRA5551:      {0x00001001, 0x00000001, 0x00000000, 0xffffffff, 0x00000000, 0x00000002, 0x00000000, 0x00000105, 0x00000001, 0x00000000, 0x00000105, 0x00000000, 0x00000000, 0x00000105, 0x00000003, 0x00000000, 0x00000101},
	currentPixelBGRA4444:      {0x00001001, 0x00000001, 0x00000000, 0xffffffff, 0x00000000, 0x00000002, 0x00000000, 0x00000104, 0x00000001, 0x00000000, 0x00000104, 0x00000000, 0x00000000, 0x00000104, 0x00000003, 0x00000000, 0x00000104},
	CurrentPixelBGRA32:        {0x00002001, 0x00000001, 0x00000000, 0xffffffff, 0x00000000, 0x00000002, 0x00000000, 0x00000108, 0x00000001, 0x00000000, 0x00000108, 0x00000000, 0x00000000, 0x00000108, 0x00000003, 0x00000000, 0x00000108},
	CurrentPixelRGBA32:        {0x00002001, 0x00000001, 0x00000000, 0xffffffff, 0x00000000, 0x00000000, 0x00000000, 0x00000108, 0x00000001, 0x00000000, 0x00000108, 0x00000002, 0x00000000, 0x00000108, 0x00000003, 0x00000000, 0x00000108},
	currentPixelPalette8:      {0x00000801, 0x00000002, 0x00000000, 0xffffffff, 0x00000000, 0x00000010, 0x00000003, 0x00000108, 0x00000013, 0x00000005, 0x00000100, 0x00000013, 0x00000005, 0x00000100, 0x00000013, 0x00000005, 0x00000100},
	currentPixelPaletteAlpha8: {0x00000801, 0x00000003, 0x00000000, 0xffffffff, 0x00000000, 0x00000010, 0x00000003, 0x00000108, 0x00000013, 0x00000005, 0x00000100, 0x00000013, 0x00000005, 0x00000100, 0x00000013, 0x00000005, 0x00000100},
	currentPixelDXT1:          {0x00000001, 0x00000004, 0x00000000, 0xffffffff, 0x00000000, 0x00000004, 0x00000004, 0x00000100, 0x00000013, 0x00000005, 0x00000100, 0x00000013, 0x00000005, 0x00000100, 0x00000013, 0x00000005, 0x00000100},
	currentPixelDXT3:          {0x00000001, 0x00000005, 0x00000000, 0xffffffff, 0x00000000, 0x00000004, 0x00000004, 0x00000100, 0x00000013, 0x00000005, 0x00000100, 0x00000013, 0x00000005, 0x00000100, 0x00000013, 0x00000005, 0x00000100},
	currentPixelDXT5:          {0x00000001, 0x00000006, 0x00000000, 0xffffffff, 0x00000000, 0x00000004, 0x00000004, 0x00000100, 0x00000013, 0x00000005, 0x00000100, 0x00000013, 0x00000005, 0x00000100, 0x00000013, 0x00000005, 0x00000100},
	currentPixelBump16:        {0x00001001, 0x00000008, 0x00000000, 0xffffffff, 0x00000000, 0x00000005, 0x00000000, 0x00000108, 0x00000006, 0x00000000, 0x00000108, 0x00000013, 0x00000005, 0x00000100, 0x00000013, 0x00000005, 0x00000100},
	currentPixelBump32:        {0x00002001, 0x00000009, 0x00000000, 0xffffffff, 0x00000000, 0x00000005, 0x00000000, 0x00000108, 0x00000006, 0x00000000, 0x00000108, 0x00000009, 0x00000000, 0x00000008, 0x0000000e, 0x00000005, 0x00000008},
}

func (p *CurrentPixelData) loadSourceLegacyFormat(wire NIFPixelData) error {
	if err := p.valid(); err != nil {
		return err
	}
	bpp := uint8(wire.BitsPerPixel)
	p.value.BitsPerPixel = uint32(bpp)
	p.value.Format = wire.Format
	p.value.RendererHint = 0xffffffff
	p.value.ExtraData, p.value.Tiling, p.value.Flags = 0, 0, 1
	masks := wire.Masks
	var descriptor CurrentPixelDataDescriptor
	switch wire.Format {
	case 0:
		switch {
		case bpp == 16 && masks == ([4]uint32{0xf800, 0x7e0, 0x1f, 0}):
			descriptor = currentPixelBGR565
		case bpp == 24 && masks == ([4]uint32{0xff, 0xff00, 0xff0000, 0}):
			descriptor = currentPixelRGB24
		case bpp == 24 && masks == ([4]uint32{0xff0000, 0xff00, 0xff, 0}):
			descriptor = currentPixelBGR24
		}
	case 1:
		switch {
		case bpp == 16 && masks == ([4]uint32{0x1f, 0x3e0, 0x7c00, 0x8000}):
			descriptor = currentPixelRGBA5551
		case bpp == 16 && masks == ([4]uint32{0x7c00, 0x3e0, 0x1f, 0x8000}):
			descriptor = currentPixelBGRA5551
		case bpp == 16 && masks == ([4]uint32{0xf00, 0xf0, 0xf, 0xf000}):
			descriptor = currentPixelBGRA4444
		case bpp == 32:
			descriptor = CurrentPixelRGBA32
			if masks == ([4]uint32{0xff0000, 0xff00, 0xff, 0xff000000}) {
				descriptor = CurrentPixelBGRA32
			}
		}
	case 2:
		if bpp == 8 {
			descriptor = currentPixelPalette8
		}
	case 3:
		if bpp == 8 {
			descriptor = currentPixelPaletteAlpha8
		}
	case 4:
		descriptor = currentPixelDXT1
	case 5:
		descriptor = currentPixelDXT3
	case 6:
		descriptor = currentPixelDXT5
	case 8:
		descriptor = currentPixelBump16
	case 9:
		descriptor = currentPixelBump32
	}
	if descriptor == 0 {
		p.value.Format = 16
		return nil
	}
	copyCurrentLegacyPixelDescriptor(&p.value, currentLegacyPixelDescriptors[descriptor])
	return nil
}

func copyCurrentLegacyPixelDescriptor(value *NIFPixelData, words [17]uint32) {
	value.Flags = uint8(words[0])
	value.BitsPerPixel = uint32(uint8(words[0] >> 8))
	value.Format, value.Tiling = words[1], words[2]
	value.RendererHint, value.ExtraData = words[3], words[4]
	for i := range value.Channels {
		at := 5 + 3*i
		value.Channels[i] = NIFPixelChannel{
			Type: words[at], Convention: words[at+1],
			Bits: uint8(words[at+2]), Signed: uint8(words[at+2]>>8) != 0,
		}
	}
}
