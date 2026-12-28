// SPDX-License-Identifier: MIT
package nap

import "bytes"

type currentStringPaletteCString struct {
	buffer *currentStringPaletteBuffer
	offset uint32
}

func (p currentStringPaletteCString) span(n uint32) ([]byte, error) {
	if p.buffer == nil || p.buffer.freed {
		return nil, unsupportedCurrent("StringPalette CString has no live allocation")
	}
	end := uint64(p.offset) + uint64(n)
	if end > uint64(p.buffer.size) || end > uint64(len(p.buffer.bytes)) {
		return nil, unsupportedCurrent("StringPalette CString read exceeds its known allocation")
	}
	return p.buffer.bytes[p.offset:uint32(end)], nil
}

func (p currentStringPaletteCString) strlen() (uint32, error) {
	if p.buffer == nil || p.buffer.freed {
		return 0, unsupportedCurrent("StringPalette CString has no live allocation")
	}
	limit := uint64(p.buffer.size)
	if known := uint64(len(p.buffer.bytes)); known < limit {
		limit = known
	}
	if uint64(p.offset) >= limit {
		return 0, unsupportedCurrent("StringPalette CString strlen reaches an unknown byte or allocation boundary")
	}
	if end := bytes.IndexByte(p.buffer.bytes[p.offset:limit], 0); end >= 0 {
		return uint32(end), nil
	}
	return 0, unsupportedCurrent("StringPalette CString strlen reaches an unknown byte or allocation boundary")
}
