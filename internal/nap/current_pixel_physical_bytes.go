// SPDX-License-Identifier: MIT
package nap

import "errors"

func (p *CurrentPixelData) ReadPhysicalBytes(offset uint32, destination []byte) error {
	if err := p.valid(); err != nil {
		return err
	}
	s := p.sourceStorage
	if s == nil {
		return unsupportedCurrent("pixel byte read lacks its actual allocation layout")
	}
	end := uint64(offset) + uint64(len(destination))
	if end > s.bytes {
		return errors.New("pixel byte read exceeds the physical allocation")
	}
	n := uint64(len(p.value.MipMaps))
	if n != uint64(p.sourceMipCount) {
		return unsupportedCurrent("pixel byte read lacks complete mip tables")
	}
	for i := range destination {
		value, err := p.readPhysicalAllocationByte(s, uint64(offset)+uint64(i))
		if err != nil {
			return err
		}
		destination[i] = value
	}
	return nil
}

func (p *CurrentPixelData) readPhysicalAllocationByte(s *currentSourcePixelStorage, at uint64) (byte, error) {
	if s == nil || at >= s.bytes {
		return 0, errors.New("pixel byte read exceeds the physical allocation")
	}
	if at < s.widthOffset {
		stride := (uint64(s.bytesPerFace) + 3) &^ uint64(3)
		if stride == 0 {
			return 0, errors.New("pixel face stride is zero")
		}
		face, within := at/stride, at%stride
		if within >= uint64(s.bytesPerFace) {
			return 0, unsupportedCurrent("pixel byte read reached unknown alignment padding")
		}
		value, known := p.knownSourcePixelByte(face*uint64(s.bytesPerFace) + within)
		if !known {
			return 0, unsupportedCurrent("pixel byte read reached unknown payload")
		}
		return value, nil
	}
	var word uint32
	var base uint64
	switch {
	case at < s.heightOffset:
		base = s.widthOffset
		index := (at - base) / 4
		if index >= uint64(len(p.value.MipMaps)) {
			return 0, unsupportedCurrent("pixel width read reached unknown allocation bytes")
		}
		word = p.value.MipMaps[index].Width
	case at < s.mipOffset:
		base = s.heightOffset
		index := (at - base) / 4
		if index >= uint64(len(p.value.MipMaps)) {
			return 0, unsupportedCurrent("pixel height read reached unknown allocation bytes")
		}
		word = p.value.MipMaps[index].Height
	default:
		base = s.mipOffset
		index := (at - base) / 4
		allocated := (s.heightOffset - s.widthOffset) / 4
		if index == allocated {
			word = p.value.BytesPerFace
		} else if index < allocated && index < uint64(len(p.value.MipMaps)) {
			word = p.value.MipMaps[index].Offset
		} else {
			return 0, unsupportedCurrent("pixel offset read reached unknown allocation bytes")
		}
	}
	return byte(word >> uint(((at-base)%4)*8)), nil
}
