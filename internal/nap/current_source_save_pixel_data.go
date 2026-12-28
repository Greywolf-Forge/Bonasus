// SPDX-License-Identifier: MIT
package nap

import "encoding/binary"

func (s *currentSourceStream) savePixelDescriptor(p *CurrentPixelData) error {
	word := func(get func() uint32) error {
		if err := p.valid(); err != nil {
			return err
		}
		return s.saveU32(get())
	}
	octet := func(get func() byte) error {
		if err := p.valid(); err != nil {
			return err
		}
		return s.saveByte(get())
	}
	if err := word(func() uint32 { return p.value.Format }); err != nil {
		return err
	}
	if err := octet(func() byte { return byte(p.value.BitsPerPixel) }); err != nil {
		return err
	}
	if err := word(func() uint32 { return p.value.RendererHint }); err != nil {
		return err
	}
	if err := word(func() uint32 { return p.value.ExtraData }); err != nil {
		return err
	}
	if err := octet(func() byte { return p.value.Flags }); err != nil {
		return err
	}
	if err := word(func() uint32 { return p.value.Tiling }); err != nil {
		return err
	}
	for i := 0; i < 4; i++ {
		if err := word(func() uint32 { return p.value.Channels[i].Type }); err != nil {
			return err
		}
		if err := word(func() uint32 { return p.value.Channels[i].Convention }); err != nil {
			return err
		}
		if err := octet(func() byte { return p.value.Channels[i].Bits }); err != nil {
			return err
		}
		if err := octet(func() byte {
			if p.value.Channels[i].Signed {
				return 1
			}
			return 0
		}); err != nil {
			return err
		}
	}
	return nil
}

type currentPixelSaveTable uint8

const (
	currentPixelSaveWidth currentPixelSaveTable = iota
	currentPixelSaveHeight
	currentPixelSaveOffset
)

func (p *CurrentPixelData) sourcePixelSaveWord(table currentPixelSaveTable, index uint32) (uint32, error) {
	if err := p.valid(); err != nil {
		return 0, err
	}
	a := p.sourceStorage
	if a == nil {
		return 0, unsupportedCurrent("SOURCE PixelData Save table read lacks its physical allocation")
	}
	var base uint64
	switch table {
	case currentPixelSaveWidth:
		base = a.widthOffset
	case currentPixelSaveHeight:
		base = a.heightOffset
	case currentPixelSaveOffset:
		base = a.mipOffset
	default:
		return 0, unsupportedCurrent("SOURCE PixelData Save has no such physical table")
	}

	offset := uint64(uint32(base) + index*4)
	if offset+4 > a.bytes {
		return 0, unsupportedCurrent("SOURCE PixelData Save table read exceeds its physical allocation")
	}
	var raw [4]byte
	for i := range raw {
		value, err := p.readPhysicalAllocationByte(a, offset+uint64(i))
		if err != nil {
			return 0, err
		}
		raw[i] = value
	}
	return binary.LittleEndian.Uint32(raw[:]), nil
}

func (p *CurrentPixelData) sourcePixelSaveEndOffset() (uint32, error) {
	if err := p.valid(); err != nil {
		return 0, err
	}
	return p.sourcePixelSaveWord(currentPixelSaveOffset, p.sourceMipCount)
}

func (s *currentSourceStream) savePixelData(p *CurrentPixelData) error {
	if err := s.savePixelDescriptor(p); err != nil {
		return err
	}
	if err := p.valid(); err != nil {
		return err
	}
	if err := s.saveLink(currentSourceRootReference{palette: p.palette}); err != nil {
		return err
	}
	if err := p.valid(); err != nil {
		return err
	}
	if err := s.saveU32(p.sourceMipCount); err != nil {
		return err
	}
	if err := p.valid(); err != nil {
		return err
	}
	if err := s.saveU32(p.value.BytesPerPixel); err != nil {
		return err
	}
	for i := uint32(0); ; i++ {
		if err := p.valid(); err != nil {
			return err
		}
		if i >= p.sourceMipCount {
			break
		}
		for _, table := range [...]currentPixelSaveTable{currentPixelSaveWidth, currentPixelSaveHeight, currentPixelSaveOffset} {
			word, err := p.sourcePixelSaveWord(table, i)
			if err != nil {
				return err
			}
			if err := s.saveU32(word); err != nil {
				return err
			}
		}
	}
	end, err := p.sourcePixelSaveEndOffset()
	if err != nil {
		return err
	}
	if err := s.saveU32(end); err != nil {
		return err
	}
	if err := p.valid(); err != nil {
		return err
	}
	if err := s.saveU32(p.value.Faces); err != nil {
		return err
	}
	end, err = p.sourcePixelSaveEndOffset()
	if err != nil {
		return err
	}
	n := end * p.value.Faces
	if n == 0 {
		return s.saveBytes(nil)
	}
	a := p.sourceStorage
	if uint64(n) > a.bytes {
		return unsupportedCurrent("SOURCE PixelData Save bulk exceeds its physical allocation")
	}

	var raw []byte
	for at := uint32(0); at < n; at++ {
		value, err := p.readPhysicalAllocationByte(a, uint64(at))
		if err != nil {
			return err
		}
		raw = append(raw, value)
	}
	return s.saveBytes(raw)
}
