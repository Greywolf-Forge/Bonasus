// SPDX-License-Identifier: MIT
package nap

func currentSourceStencilProperty(p *currentPropertyLifetime) error {
	if err := currentSourcePropertyObjectNETHeader(p); err != nil {
		return err
	}
	if p.kind != "NiStencilProperty" {
		return unsupportedCurrent("SOURCE Stencil Save lost its physical typed receiver")
	}
	return nil
}

func (s *currentSourceStream) saveStencilProperty(p *currentPropertyLifetime) error {
	if err := s.savePropertyObjectNET(p); err != nil {
		return err
	}
	masks := [...]uint16{0x0001, 0x000e, 0, 0, 0x0070, 0x0380, 0x1c00, 0x6000}
	shifts := [...]uint{0, 1, 0, 0, 4, 7, 10, 13}
	for field, mask := range masks {
		if err := currentSourceStencilProperty(p); err != nil {
			return err
		}
		var value uint32
		if mask != 0 {
			if p.flagsKnown&mask != mask {
				return unsupportedCurrent("SOURCE Stencil Save has unknown reached flag bits %04x", mask)
			}
			value = uint32(p.flags&mask) >> shifts[field]
		} else if field == 2 {
			value = p.stencilReference
		} else {
			value = p.stencilMask
		}
		var err error
		if field == 0 {
			err = s.saveByte(byte(value))
		} else {
			err = s.saveU32(value)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
