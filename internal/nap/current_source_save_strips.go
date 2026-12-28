// SPDX-License-Identifier: MIT
package nap

import "encoding/binary"

func (s *currentSourceStream) saveTriStripsData(d *CurrentGeometryData) error {
	if _, err := currentSourceStaticTriDataPayload(d); err != nil {
		return err
	}
	if d.current.kind != "NiTriStripsData" {
		return unsupportedCurrent("SOURCE TriStripsData Save requires its typed physical receiver")
	}
	if err := s.saveTriBasedGeometryData(d); err != nil {
		return err
	}
	if _, err := currentSourceStaticTriDataPayload(d); err != nil {
		return err
	}
	if err := s.saveU16(d.current.stripCount); err != nil {
		return err
	}
	v, err := currentSourceStaticTriDataPayload(d)
	if err != nil {
		return err
	}
	count := d.current.stripCount
	if count == 0 {
		return nil
	}
	if v.SourceStrips == nil || int(count) > d.current.stripLengthsKnown {
		return unsupportedCurrent("SOURCE TriStripsData Save reaches unknown length WORD prefix")
	}

	if err := s.saveGeometryU16Prefix(v.SourceStrips.Lengths, uint32(count)); err != nil {
		return err
	}
	if _, err := currentSourceStaticTriDataPayload(d); err != nil {
		return err
	}
	present := byte(0)
	if d.stripPoints != nil {
		present = 1
	}
	if err := s.saveByte(present); err != nil {
		return err
	}
	if present == 0 {
		return nil
	}
	v, err = currentSourceStaticTriDataPayload(d)
	if err != nil {
		return err
	}

	words := uint16(d.current.stripCount*2 + v.TriangleCount)
	points := d.stripPoints
	raw := make([]byte, int(words)*2)
	for i := 0; i < int(words); i++ {
		value, err := points.ReadWord(i)
		if err != nil {
			return err
		}
		binary.LittleEndian.PutUint16(raw[i*2:], value)
	}
	return s.saveBytes(raw)
}
