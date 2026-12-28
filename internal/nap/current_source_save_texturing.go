// SPDX-License-Identifier: MIT
package nap

import "math"

func currentSourceTexturingPayload(p *currentPropertyLifetime) (*NIFTexturingPropertyRaw, error) {
	if err := currentSourcePropertyObjectNETHeader(p); err != nil {
		return nil, err
	}
	if p.kind != "NiTexturingProperty" || p.texturing == nil || p.texturing.current != p {
		return nil, unsupportedCurrent("SOURCE TexturingProperty lost its physical payload alias")
	}
	return p.texturing, nil
}

func currentSourceTexturingMap(p *currentPropertyLifetime, index int, shader bool) (*currentTextureMapLifetime, error) {
	v, err := currentSourceTexturingPayload(p)
	if err != nil {
		return nil, err
	}
	var d *NIFTextureDescriptorRaw
	if shader {
		if !p.shaderAllocated || p.shaderFreed || index >= int(p.shaderCapacity) || index >= len(v.ShaderTextures) {
			return nil, unsupportedCurrent("SOURCE TexturingProperty reached an absent shader pointer cell")
		}
		d = &v.ShaderTextures[index].Texture
	} else {
		if p.normalFreed || index >= int(p.normalCapacity) || index >= len(v.Textures) {
			return nil, unsupportedCurrent("SOURCE TexturingProperty reached an absent normal pointer cell")
		}
		d = &v.Textures[index]
	}
	if d.currentMap == nil && d.Enabled {
		return nil, unsupportedCurrent("SOURCE TexturingProperty Map has no physical constructor")
	}
	return d.currentMap, nil
}

func currentSourceMapPayload(m *currentTextureMapLifetime) (*NIFTextureDescriptorRaw, error) {
	if m == nil || m.terminal || m.retired || m.property == nil {
		return nil, unsupportedCurrent("SOURCE Map Save reached no live captured allocation")
	}
	p, err := currentSourceTexturingPayload(m.property)
	if err != nil {
		return nil, err
	}
	index := m.propertySlot
	if index < 0 {
		return nil, unsupportedCurrent("SOURCE Map lost its physical property slot")
	}
	var d *NIFTextureDescriptorRaw
	if m.shaderSlot {
		if !m.property.shaderAllocated || m.property.shaderFreed || index >= int(m.property.shaderCapacity) || index >= len(p.ShaderTextures) {
			return nil, unsupportedCurrent("SOURCE Map lost its shader pointer cell")
		}
		d = &p.ShaderTextures[index].Texture
	} else {
		if m.property.normalFreed || index >= int(m.property.normalCapacity) || index >= len(p.Textures) {
			return nil, unsupportedCurrent("SOURCE Map lost its normal pointer cell")
		}
		d = &p.Textures[index]
	}
	if d.currentMap != m {
		return nil, unsupportedCurrent("SOURCE Map pointer cell no longer contains the captured allocation")
	}
	return d, nil
}

func currentSourceMapTexture(m *currentTextureMapLifetime) (currentSourceRootReference, error) {
	d, err := currentSourceMapPayload(m)
	if err != nil {
		return currentSourceRootReference{}, err
	}
	if d.currentSource == nil {
		return currentSourceRootReference{}, unsupportedCurrent("SOURCE Map reached an unknown texture pointer")
	}
	ref := d.currentSource.Borrow()
	if ref.multipleAllocations() || ref.rendered != nil || ref.direct != nil {
		return currentSourceRootReference{}, unsupportedCurrent("SOURCE Map texture requires its qualified typed Register/Save reference")
	}
	return currentSourceRootReference{texture: ref.source}, nil
}

func (s *currentSourceStream) registerSaveTexturing(p *currentPropertyLifetime) error {
	if err := s.registerSavePropertyObjectNET(p); err != nil {
		return err
	}
	registerMap := func(m *currentTextureMapLifetime) error {
		if m == nil {
			return nil
		}
		ref, err := currentSourceMapTexture(m)
		if err != nil || ref.isNull() {
			return err
		}
		_, err = s.registerSaveObject(ref)
		return err
	}
	for i := 0; ; i++ {
		if _, err := currentSourceTexturingPayload(p); err != nil {
			return err
		}
		if i >= int(p.normalHighWater) {
			break
		}
		m, err := currentSourceTexturingMap(p, i, false)
		if err != nil {
			return err
		}
		if err := registerMap(m); err != nil {
			return err
		}
	}
	if _, err := currentSourceTexturingPayload(p); err != nil {
		return err
	}
	if !p.shaderAllocated {
		return nil
	}
	for i := 0; ; i++ {
		if _, err := currentSourceTexturingPayload(p); err != nil {
			return err
		}

		if !p.shaderAllocated || p.shaderFreed {
			return unsupportedCurrent("SOURCE Texturing Register lost its reached shader bank")
		}
		if i >= int(p.shaderHighWater) {
			return nil
		}
		m, err := currentSourceTexturingMap(p, i, true)
		if err != nil {
			return err
		}
		if err := registerMap(m); err != nil {
			return err
		}
	}
}

func (s *currentSourceStream) saveTexturingProperty(p *currentPropertyLifetime) error {
	if err := s.savePropertyObjectNET(p); err != nil {
		return err
	}
	if _, err := currentSourceTexturingPayload(p); err != nil {
		return err
	}
	if p.flagsKnown&0x000e != 0x000e {
		return unsupportedCurrent("SOURCE Texturing Save reached unknown ApplyMode bits")
	}
	if err := s.saveU32(uint32(p.flags >> 1 & 7)); err != nil {
		return err
	}
	if _, err := currentSourceTexturingPayload(p); err != nil {
		return err
	}
	count := p.normalHighWater
	if err := s.saveU32(uint32(count)); err != nil {
		return err
	}
	if err := s.saveTexturingMaps(p, count, false); err != nil {
		return err
	}
	if _, err := currentSourceTexturingPayload(p); err != nil {
		return err
	}
	if !p.shaderAllocated {
		return s.saveU32(0)
	}
	if p.shaderFreed {
		return unsupportedCurrent("SOURCE Texturing Save reached a freed shader bank")
	}
	count = p.shaderHighWater
	if err := s.saveU32(uint32(count)); err != nil {
		return err
	}
	return s.saveTexturingMaps(p, count, true)
}
func (s *currentSourceStream) saveTexturingMaps(p *currentPropertyLifetime, count uint16, shader bool) error {
	for i := 0; i < int(count); i++ {
		m, err := currentSourceTexturingMap(p, i, shader)
		if err != nil {
			return err
		}
		var present byte
		if m != nil {
			present = 1
		}
		if err := s.saveByte(present); err != nil {
			return err
		}
		if m != nil {
			if err := s.saveTextureMap(m); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *currentSourceStream) saveTextureMap(m *currentTextureMapLifetime) error {
	if _, err := currentSourceMapPayload(m); err != nil {
		return err
	}
	kind := m.kind
	if kind > 2 {
		return unsupportedCurrent("SOURCE Map Save has an unqualified physical v8")
	}
	if err := s.saveOrdinaryTextureMap(m); err != nil {
		return err
	}
	switch kind {
	case 1:
		for field := 0; field < 6; field++ {
			if _, err := currentSourceMapPayload(m); err != nil {
				return err
			}
			var value float32
			switch field {
			case 0:
				value = m.bumpLuma.X
			case 1:
				value = m.bumpLuma.Y
			case 2:
				value = m.bumpMatrix.X
			case 3:
				value = m.bumpMatrix.Y
			case 4:
				value = m.bumpMatrix.Z
			case 5:
				value = m.bumpMatrix.W
			}
			if err := s.saveFloat(value); err != nil {
				return err
			}
		}
	case 2:
		if _, err := currentSourceMapPayload(m); err != nil {
			return err
		}
		if !m.shaderSlot {
			return unsupportedCurrent("SOURCE Shader Map lost its physical ID suffix")
		}
		return s.saveU32(m.property.texturing.ShaderTextures[m.propertySlot].ShaderID)
	}
	return nil
}

func (s *currentSourceStream) saveOrdinaryTextureMap(m *currentTextureMapLifetime) error {
	ref, err := currentSourceMapTexture(m)
	if err != nil {
		return err
	}
	if err := s.saveLink(ref); err != nil {
		return err
	}
	for field := 0; field < 3; field++ {
		d, err := currentSourceMapPayload(m)
		if err != nil {
			return err
		}
		var value uint32
		switch field {
		case 0:
			if m.flagsKnown&0x000f != 0x000f {
				return unsupportedCurrent("SOURCE Map Save reached unknown Clamp bits")
			}
			value = uint32(m.flags & 15)
		case 1:
			if m.flagsKnown&0x01f0 != 0x01f0 {
				return unsupportedCurrent("SOURCE Map Save reached unknown Filter bits")
			}
			value = uint32(m.flags >> 4 & 31)
		case 2:
			value = d.UVSet
		}
		if err := s.saveU32(value); err != nil {
			return err
		}
	}
	d, err := currentSourceMapPayload(m)
	if err != nil {
		return err
	}
	if err := d.checkCurrentTextureTransformPointer(); err != nil {
		return err
	}
	var present byte
	if d.HasTransform {
		present = 1
	}
	if err := s.saveByte(present); err != nil {
		return err
	}
	d, err = currentSourceMapPayload(m)
	if err != nil {
		return err
	}
	if err := d.checkCurrentTextureTransformPointer(); err != nil {
		return err
	}
	if !d.HasTransform {
		return nil
	}
	return s.saveTextureTransform(d.Transform.current.allocation)
}

func (s *currentSourceStream) saveTextureTransform(t *NIFTextureTransformRaw) error {
	for field := 0; field < 8; field++ {
		if t == nil || t.current.allocation != t || !t.current.initialized || t.current.retired || (t.current.owner != nil && t.current.owner.terminal) {
			return unsupportedCurrent("SOURCE Transform Save reached no live captured allocation")
		}
		var word uint32
		switch field {
		case 0:
			word = math.Float32bits(t.Offset.X)
		case 1:
			word = math.Float32bits(t.Offset.Y)
		case 2:
			word = math.Float32bits(t.Scale.X)
		case 3:
			word = math.Float32bits(t.Scale.Y)
		case 4:
			word = math.Float32bits(t.Rotation)
		case 5:
			word = t.Method
		case 6:
			word = math.Float32bits(t.Origin.X)
		case 7:
			word = math.Float32bits(t.Origin.Y)
		}
		if err := s.saveU32(word); err != nil {
			return err
		}
	}
	return nil
}
