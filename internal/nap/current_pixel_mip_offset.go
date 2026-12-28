// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"errors"
	"math"
)

func (p *CurrentPixelData) ReadMipOffset(index uint32) (uint32, error) {
	if err := p.valid(); err != nil {
		return 0, err
	}
	s := p.sourceStorage
	if s == nil {
		return 0, unsupportedCurrent("pixel mip offset read lacks its actual allocation")
	}

	start := s.mipOffset + uint64(index)*4
	if start > math.MaxUint32 || start+4 > s.bytes {
		return 0, errors.New("pixel mip offset read exceeds the physical allocation")
	}
	var word [4]byte
	if err := p.ReadPhysicalBytes(uint32(start), word[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(word[:]), nil
}
