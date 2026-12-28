// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"math/bits"
)

type currentDDS16Channel struct {
	mask  uint16
	shift uint8
	width uint8
}

func (h DDSHeader) currentSourceDDSRGB16Channels() ([4]currentDDS16Channel, bool) {
	var channels [4]currentDDS16Channel
	if h.FourCC != "" || h.FourCCRaw != 0 || h.RGBBitCount != 16 ||
		h.PixelFormatFlags != 0x40 && h.PixelFormatFlags != 0x41 {
		return channels, false
	}
	masks := [4]uint32{h.RMask, h.GMask, h.BMask, 0}

	if h.PixelFormatFlags&1 != 0 {
		masks[3] = h.AMask
	}
	var used uint32
	for i, mask := range masks {
		if i == 3 && mask == 0 {
			continue
		}
		if mask == 0 || mask&^0xffff != 0 || used&mask != 0 {
			return channels, false
		}
		shift := bits.TrailingZeros32(mask)
		field := mask >> shift
		width := bits.OnesCount32(field)
		if width > 8 || field&(field+1) != 0 {
			return channels, false
		}
		channels[i] = currentDDS16Channel{mask: uint16(mask), shift: uint8(shift), width: uint8(width)}
		used |= mask
	}
	return channels, true
}

func (h DDSHeader) currentSourceDDSRGB16() bool {
	_, ok := h.currentSourceDDSRGB16Channels()
	return ok
}

func (h DDSHeader) currentSourceDDSColorHasAlpha() bool {
	return h.RGBBitCount == 32 || h.RGBBitCount == 16 && h.PixelFormatFlags&1 != 0 && h.AMask != 0
}

func (c currentDDS16Channel) expand(word uint16) byte {
	value := uint32(word&c.mask) >> c.shift
	value <<= 8 - c.width
	for filled := c.width; filled < 8; filled *= 2 {
		value |= value >> filled
	}
	return byte(value)
}

func currentSourceDDSRGB16Value(h DDSHeader, payload []byte, levels uint32) (NIFPixelData, error) {
	channels, ok := h.currentSourceDDSRGB16Channels()
	if !ok {
		return NIFPixelData{}, unsupportedCurrent("CURRENT DDS RGB16 requires qualified packed channels")
	}
	alpha := channels[3].mask != 0
	value, err := currentSourceDDSColorLayout(h, len(payload), levels, alpha)
	if err != nil {
		return NIFPixelData{}, err
	}

	value.Pixels = make([]byte, int(value.BytesPerFace))
	to := 0
	for from := 0; from < len(payload); from += 2 {
		word := binary.LittleEndian.Uint16(payload[from:])
		for i := uint32(0); i < value.BytesPerPixel; i++ {
			value.Pixels[to] = channels[i].expand(word)
			to++
		}
	}
	return value, nil
}
