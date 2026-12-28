// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"fmt"
	"math"
)

func (h DDSHeader) directColorBytes() int {
	if h.FourCC != "" || h.FourCCRaw != 0 {
		return 0
	}
	switch {
	case h.currentSourceDDSRGB16():
		return 2
	case h.currentSourceDDSRGB24():
		return 3
	case h.directColor32():
		return 4
	default:
		return 0
	}
}

func (h DDSHeader) rgbaBytes(wireBytes int) (int, error) {
	stride := h.directColorBytes()
	if stride == 0 || wireBytes < 0 || wireBytes%stride != 0 {
		return 0, fmt.Errorf("unsupported or incomplete DDS direct-color texels")
	}
	count := wireBytes / stride
	if count > math.MaxInt/4 {
		return 0, fmt.Errorf("DDS RGBA buffer exceeds address space")
	}
	return count * 4, nil
}

func (h DDSHeader) DecodeRGBA(src []byte) ([]byte, error) {
	size, err := h.rgbaBytes(len(src))
	if err != nil {
		return nil, err
	}
	dst := make([]byte, size)
	switch h.RGBBitCount {
	case 32:
		h.CopyRGBA32(dst, src)
	case 24:
		for from, to := 0, 0; from < len(src); from, to = from+3, to+4 {
			dst[to], dst[to+1], dst[to+2], dst[to+3] = src[from+2], src[from+1], src[from], 255
		}
	case 16:
		channels, _ := h.currentSourceDDSRGB16Channels()
		for from, to := 0, 0; from < len(src); from, to = from+2, to+4 {
			word := binary.LittleEndian.Uint16(src[from:])
			dst[to], dst[to+1], dst[to+2] = channels[0].expand(word), channels[1].expand(word), channels[2].expand(word)
			dst[to+3] = 255
			if channels[3].mask != 0 {
				dst[to+3] = channels[3].expand(word)
			}
		}
	}
	return dst, nil
}
