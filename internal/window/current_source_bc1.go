// SPDX-License-Identifier: MIT
package window

import (
	"bonasusx5/internal/codec/bc"
	"encoding/binary"
)

func (u currentSourceTextureUpload) hasBC1Alpha() bool {
	data, w, h := u.payload, u.width, u.height
	for range u.levels {
		for y := uint32(0); y < h; y += 4 {
			for x := uint32(0); x < w; x += 4 {
				b := data[:8]
				data = data[8:]
				if binary.LittleEndian.Uint16(b) > binary.LittleEndian.Uint16(b[2:]) {
					continue
				}
				for row := uint32(0); row < min(4, h-y); row++ {
					s := b[4+row]
					if s&(s>>1)&0x55&byte((1<<(2*min(4, w-x)))-1) != 0 {
						return true
					}
				}
			}
		}
		w, h = max(1, w/2), max(1, h/2)
	}
	return false
}

func (u currentSourceTextureUpload) nativeTransport(expanded bool) (int32, []currentSourceTextureLevel, error) {
	parts := u.nativeLevels()
	if u.nativeFormat != godotSourceTextureDXT1 || (!expanded && !u.hasBC1Alpha()) {
		return u.nativeFormat, parts, nil
	}
	decoded := make([]currentSourceTextureLevel, len(parts))
	for i, part := range parts {
		pixels, err := bc.DecodeBC1(part.width, part.height, int(part.levels), part.payload)
		if err != nil {
			return 0, nil, err
		}
		part.payload = pixels
		decoded[i] = part
	}
	return godotSourceTextureRGBA8, decoded, nil
}
