// SPDX-License-Identifier: MIT
package nap

import "encoding/binary"

func (r *nifRecordReader) readCurrentStencilProperty() error {
	if err := r.readNiProperty(); err != nil {
		return err
	}
	p, err := r.passivePropertyReceiver("NiStencilProperty")
	if err != nil {
		return err
	}
	if r.version < 0x0a000102 {

		if err := r.skip(2, "legacy stencil flags"); err != nil {
			return err
		}
	}
	if p == nil {

		if _, err := r.readBool("stencil enabled"); err != nil {
			return err
		}
		return r.skip(28, "stencil modes")
	}
	f := nifFields{r: r}
	flags := func(andMask, orValue uint16) {
		p.flags = p.flags&andMask | orValue
		p.flagsKnown = p.flagsKnown&andMask | ^andMask | orValue
	}
	f.sourceBytes(1, func(raw []byte) error {
		if len(raw) == 1 {
			value := uint16(0)
			if raw[0] != 0 {
				value = 1
			}
			flags(0xfffe, value)
		}
		return nil
	})
	enum := func(andMask uint16, shift uint) {
		f.sourceBytes(4, func(raw []byte) error {
			if len(raw) == 4 {

				flags(andMask, uint16(binary.LittleEndian.Uint32(raw)<<shift))
			}
			return nil
		})
	}
	direct := func(target *uint32) {
		f.sourceBytes(4, func(raw []byte) error {
			var bits [4]byte
			binary.LittleEndian.PutUint32(bits[:], *target)
			copy(bits[:], raw)
			*target = binary.LittleEndian.Uint32(bits[:])
			return nil
		})
	}
	enum(0xfff1, 1)
	direct(&p.stencilReference)
	direct(&p.stencilMask)
	enum(0xff8f, 4)
	enum(0xfc7f, 7)
	enum(0xe3ff, 10)
	enum(0x9fff, 13)

	return f.err
}
