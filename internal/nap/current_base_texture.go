// SPDX-License-Identifier: MIT
package nap

func (p *NIFTexturingPropertyRaw) SetCurrentBaseTexture(ref CurrentSourceTextureReference) error {
	d, err := p.EnsureCurrentBaseMap()
	if err != nil {
		return err
	}
	return d.SetCurrentSourceTexture(ref)
}

func (p *NIFTexturingPropertyRaw) SetCurrentBaseFilter(value uint32) error {
	d, err := p.EnsureCurrentBaseMap()
	if err != nil {
		return err
	}
	const keep uint16 = 0xfe0f
	bits := uint16(value << 4)
	d.currentMap.flags = d.currentMap.flags&keep | bits
	d.currentMap.flagsKnown = d.currentMap.flagsKnown&keep | ^keep | bits
	d.Clamp = uint32(d.currentMap.flags & 15)
	d.Filter = uint32(d.currentMap.flags >> 4 & 31)
	return nil
}

func (p *NIFTexturingPropertyRaw) SetCurrentBaseClamp(value uint32) error {
	d, err := p.EnsureCurrentBaseMap()
	if err != nil {
		return err
	}
	const keep uint16 = 0xfff0
	bits := uint16(value)
	d.currentMap.flags = d.currentMap.flags&keep | bits
	d.currentMap.flagsKnown = d.currentMap.flagsKnown&keep | ^keep | bits
	d.Clamp = uint32(d.currentMap.flags & 15)
	d.Filter = uint32(d.currentMap.flags >> 4 & 31)
	return nil
}
