// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"math"
)

func (f *nifFields) currentPropertyFloat(target *float32) {
	f.sourceBytes(4, func(raw []byte) error {
		if target != nil {
			var bits [4]byte
			binary.LittleEndian.PutUint32(bits[:], math.Float32bits(*target))
			copy(bits[:], raw)
			*target = math.Float32frombits(binary.LittleEndian.Uint32(bits[:]))
		}
		return nil
	})
}

func (r *nifRecordReader) readCurrentAlphaProperty() error {
	if err := r.readNiProperty(); err != nil {
		return err
	}
	p, err := r.passivePropertyReceiver("NiAlphaProperty")
	if err != nil {
		return err
	}
	f := nifFields{r: r}
	f.sourceBytes(2, func(raw []byte) error {
		if p != nil {
			var bits [2]byte
			binary.LittleEndian.PutUint16(bits[:], p.alpha.Flags)
			copy(bits[:], raw)
			p.alpha.Flags = binary.LittleEndian.Uint16(bits[:])
			if r.version < 0x0a000102 {
				p.alpha.Flags &= 0x3fff
			}
		}
		return nil
	})
	f.sourceBytes(1, func(raw []byte) error {
		if p != nil && len(raw) == 1 {
			p.alpha.Threshold = raw[0]
		}
		return nil
	})
	return f.err
}

func (r *nifRecordReader) readCurrentMaterialProperty() error {
	if err := r.readNiProperty(); err != nil {
		return err
	}
	p, err := r.passivePropertyReceiver("NiMaterialProperty")
	if err != nil {
		return err
	}
	f := nifFields{r: r}
	if r.version < 0x0a000102 {

		f.bytes(2)
	}
	var fields []*float32
	if p != nil {
		v := p.material
		fields = []*float32{&v.Ambient.X, &v.Ambient.Y, &v.Ambient.Z,
			&v.Diffuse.X, &v.Diffuse.Y, &v.Diffuse.Z, &v.Specular.X, &v.Specular.Y, &v.Specular.Z,
			&v.Emissive.X, &v.Emissive.Y, &v.Emissive.Z, &v.Glossiness, &v.Alpha}
	}
	for n := 0; n < 14; n++ {
		var target *float32
		if p != nil {
			target = fields[n]
		}
		f.currentPropertyFloat(target)
	}
	return f.err
}

func (r *nifRecordReader) readCurrentWordProperty(kind string) error {
	if err := r.readNiProperty(); err != nil {
		return err
	}
	p, err := r.passivePropertyReceiver(kind)
	if err != nil {
		return err
	}
	if p == nil || r.version < 0x0a000102 {
		flags, err := r.readPassivePropertyFlags(p, 1)
		r.sourceInfo().PropertyFlags = &flags
		return err
	}
	f := nifFields{r: r}
	flags := p.flags
	f.sourceBytes(2, func(raw []byte) error {
		var bits [2]byte
		binary.LittleEndian.PutUint16(bits[:], p.flags)
		copy(bits[:], raw)
		flags = binary.LittleEndian.Uint16(bits[:])
		p.flags, p.flagsKnown = flags, 0xffff
		return nil
	})
	r.sourceInfo().PropertyFlags = &flags
	return f.err
}
