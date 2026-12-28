// SPDX-License-Identifier: MIT
package nap

import "encoding/binary"

func (r *nifRecordReader) readCurrentFogProperty() error {
	if err := r.readNiProperty(); err != nil {
		return err
	}
	p, err := r.passivePropertyReceiver("NiFogProperty")
	if err != nil {
		return err
	}
	if p == nil {
		return unsupportedCurrent("SOURCE Fog Load requires its physical factory")
	}
	f := nifFields{r: r}
	flags := p.flags
	if r.version < 0x0a000102 {
		flags = f.half()
		if f.err != nil {
			return f.err
		}
		if r.version < 0x05000016 {
			p.flags = ((flags >> 1) & 1) | (((flags >> 3) & 3) << 1)
		} else {
			p.flags = flags & 7
		}
	} else {
		f.sourceBytes(2, func(raw []byte) error {
			var bits [2]byte
			binary.LittleEndian.PutUint16(bits[:], p.flags)
			copy(bits[:], raw)
			flags = binary.LittleEndian.Uint16(bits[:])
			p.flags = flags
			return nil
		})
	}
	r.sourceInfo().PropertyFlags = &flags
	f.currentPropertyFloat(&p.fogDepth)
	f.currentPropertyFloat(&p.fogColor.X)
	f.currentPropertyFloat(&p.fogColor.Y)
	f.currentPropertyFloat(&p.fogColor.Z)
	depth, color := p.fogDepth, p.fogColor
	r.sourceInfo().FogDepth, r.sourceInfo().FogColor = &depth, &color
	return f.err
}

func currentSourceFogProperty(p *currentPropertyLifetime) error {
	if err := currentSourcePropertyObjectNETHeader(p); err != nil {
		return err
	}
	if p.kind != "NiFogProperty" {
		return unsupportedCurrent("SOURCE Fog Save lost its physical typed receiver")
	}
	return nil
}

func (s *currentSourceStream) saveFogProperty(p *currentPropertyLifetime) error {
	if err := s.savePropertyObjectNET(p); err != nil {
		return err
	}
	if err := currentSourceFogProperty(p); err != nil {
		return err
	}
	if err := s.saveU16(p.flags); err != nil {
		return err
	}
	for field := 0; field < 4; field++ {
		if err := currentSourceFogProperty(p); err != nil {
			return err
		}
		var value float32
		switch field {
		case 0:
			value = p.fogDepth
		case 1:
			value = p.fogColor.X
		case 2:
			value = p.fogColor.Y
		case 3:
			value = p.fogColor.Z
		}
		if err := s.saveFloat(value); err != nil {
			return err
		}
	}
	return nil
}
