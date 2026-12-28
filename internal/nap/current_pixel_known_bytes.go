// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"slices"
)

type currentKnownPixelBytes struct {
	offset uint64
	data   []byte
}

func (p *CurrentPixelData) knownSourcePixelByte(packed uint64) (byte, bool) {
	if packed < uint64(len(p.value.Pixels)) {
		return p.value.Pixels[packed], true
	}
	for _, s := range p.sourceStorage.known {
		if packed < s.offset {
			break
		}
		if packed-s.offset < uint64(len(s.data)) {
			return s.data[packed-s.offset], true
		}
	}
	return 0, false
}

func (p *CurrentPixelData) WritePixelBytes(offset uint32, value []byte) error {
	if err := p.valid(); err != nil {
		return err
	}
	s := p.sourceStorage
	if s == nil {
		return unsupportedCurrent("pixel byte write lacks its actual allocation layout")
	}
	at := uint64(offset)
	if at+uint64(len(value)) > s.alignedFacesBytes {
		return errors.New("pixel byte write exceeds physical face storage")
	}
	stride := (uint64(s.bytesPerFace) + 3) &^ uint64(3)
	wrote := false
	for len(value) != 0 {
		if stride == 0 {
			return errors.New("pixel face stride is zero")
		}
		face, within := at/stride, at%stride
		if within >= uint64(s.bytesPerFace) {
			return unsupportedCurrent("pixel byte write reached unqualified alignment padding")
		}
		count := min(uint64(len(value)), uint64(s.bytesPerFace)-within)
		p.writeKnownSourcePixels(face*uint64(s.bytesPerFace)+within, value[:count])
		if !wrote {
			p.uploadRevision++
			wrote = true
		}
		at += count
		value = value[count:]
	}
	return nil
}

func (p *CurrentPixelData) writeKnownSourcePixels(offset uint64, value []byte) {
	if len(value) == 0 {
		return
	}
	p.dirtyPixelSnapshot()
	end, prefix := offset+uint64(len(value)), uint64(len(p.value.Pixels))
	s := p.sourceStorage
	if offset <= prefix {
		if offset < prefix {
			n := min(uint64(len(value)), prefix-offset)
			copy(p.value.Pixels[offset:offset+n], value[:n])
		}
		if end > prefix {
			p.value.Pixels = append(p.value.Pixels, value[prefix-offset:]...)
		}

		for len(s.known) != 0 && s.known[0].offset <= uint64(len(p.value.Pixels)) {
			span := s.known[0]
			if span.offset+uint64(len(span.data)) > uint64(len(p.value.Pixels)) {
				p.value.Pixels = append(p.value.Pixels, span.data[uint64(len(p.value.Pixels))-span.offset:]...)
			}
			s.known[0] = currentKnownPixelBytes{}
			s.known = s.known[1:]
		}
		if len(s.known) == 0 {
			s.known = nil
		}
		return
	}
	first := 0
	for first < len(s.known) && s.known[first].offset+uint64(len(s.known[first].data)) < offset {
		first++
	}
	last, left, right := first, offset, end
	for last < len(s.known) && s.known[last].offset <= right {
		left = min(left, s.known[last].offset)
		right = max(right, s.known[last].offset+uint64(len(s.known[last].data)))
		last++
	}
	if first == last {
		s.known = slices.Insert(s.known, first, currentKnownPixelBytes{offset: offset, data: slices.Clone(value)})
		return
	}
	if last == first+1 && offset >= s.known[first].offset && end <= s.known[first].offset+uint64(len(s.known[first].data)) {
		copy(s.known[first].data[offset-s.known[first].offset:], value)
		return
	}

	merged := make([]byte, right-left)
	for _, span := range s.known[first:last] {
		copy(merged[span.offset-left:], span.data)
	}
	copy(merged[offset-left:], value)
	s.known = slices.Replace(s.known, first, last, currentKnownPixelBytes{offset: left, data: merged})
}
