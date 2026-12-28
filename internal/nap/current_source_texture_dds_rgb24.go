// SPDX-License-Identifier: MIT
package nap

import "slices"

func (h DDSHeader) currentSourceDDSRGB24() bool {
	return h.RGBBitCount == 24 && h.PixelFormatFlags == 0x40 &&
		h.RMask == 0x00ff0000 && h.GMask == 0x0000ff00 &&
		h.BMask == 0x000000ff && h.AMask == 0
}

func (h DDSHeader) currentSourceDDSLevels() uint32 {
	if h.Caps&0x400008 == 0x400008 && h.MipMapCount != 1 {
		return h.MipMapCount
	}
	return 1
}

func currentSourceDDSRGB24Value(h DDSHeader, payload []byte, levels uint32) (NIFPixelData, error) {
	if !h.currentSourceDDSRGB24() || levels == 0 {
		return NIFPixelData{}, unsupportedCurrent("CURRENT DDS RGB24 requires its qualified source descriptor and mip count")
	}
	value, err := currentSourceDDSColorLayout(h, len(payload), levels, false)
	if err != nil {
		return NIFPixelData{}, err
	}
	value.Pixels = slices.Clone(payload)

	for at := 0; at < len(value.Pixels); at += 3 {
		value.Pixels[at], value.Pixels[at+2] = value.Pixels[at+2], value.Pixels[at]
	}
	return value, nil
}
