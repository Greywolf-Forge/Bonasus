// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

func NewCurrentTextureMap(source CurrentSourceTextureReference, uv, clamp, filter uint32, transform *NIFTextureTransformRaw) (NIFTextureDescriptorRaw, error) {
	if source.source != nil {
		if _, err := source.live(); err != nil {
			return NIFTextureDescriptorRaw{}, err
		}
	}
	if transform != nil && (transform.current.allocation == nil || !transform.currentTextureBody().current.initialized || transform.currentTextureBody().current.retired || transform.currentTextureBody().current.owner != nil) {
		return NIFTextureDescriptorRaw{}, unsupportedCurrent("texture transform ownership was already transferred")
	}
	d := NIFTextureDescriptorRaw{
		Enabled: true, SourceTexture: -1,
		currentMap:    &currentTextureMapLifetime{},
		currentSource: &CurrentTextureSlot{source: source.source},
	}

	if source.source != nil {
		source.source.references++
	}
	d.UVSet = uv
	d.currentMap.flags = uint16(clamp)&0xfe0f | uint16(filter<<4)
	d.currentMap.flagsKnown = 0x01ff | uint16(clamp)&0xfe0f | uint16(filter<<4)
	d.Clamp, d.Filter = uint32(d.currentMap.flags&15), uint32(d.currentMap.flags>>4&31)
	if transform != nil {
		transform.bindCurrentTextureOwner(d.currentMap)
		d.Transform, d.HasTransform = *transform, true
	}
	return d, nil
}

func NewCurrentShaderTextureMap(source CurrentSourceTextureReference, uv, clamp, filter uint32, transform *NIFTextureTransformRaw) (NIFShaderTextureRaw, error) {
	d, err := NewCurrentTextureMap(source, uv, clamp, filter, transform)
	if err != nil {
		return NIFShaderTextureRaw{}, err
	}
	d.currentMap.kind = 2
	return NIFShaderTextureRaw{Texture: d, ShaderID: 0}, nil
}

type currentTextureMapReplacement struct {
	slot          int
	old, incoming NIFTextureDescriptorRaw
	stored        bool
	shader        bool
}

func (p *NIFTexturingPropertyRaw) ReplaceCurrentTextureMap(slot int, value *NIFTextureDescriptorRaw) error {
	state, err := currentTexturingPropertyState(p)
	if err != nil {
		return err
	}
	if state.terminal {
		return unsupportedCurrent("Map replacement reached a terminal property")
	}
	if slot < 0 || slot >= math.MaxUint16 || (slot >= 2 && slot < 6) {
		return unsupportedCurrent("Map slot %d has no qualified setter", slot)
	}
	var incoming NIFTextureDescriptorRaw
	incoming.SourceTexture = -1
	if value != nil {
		incoming = *value
	}
	if pending := state.mapReplacement; pending != nil {
		if pending.shader || pending.slot != slot || pending.incoming.currentMap != incoming.currentMap {
			return unsupportedCurrent("Map replacement must finish its pending callback first")
		}
		return p.FinishCurrentTextureMapReplacement()
	}
	if value != nil {
		m := incoming.currentMap
		if !incoming.Enabled || incoming.sourceObserved || m == nil || m.terminal || m.kind != 0 || incoming.currentSource == nil {
			return unsupportedCurrent("replacement requires a live ordinary physical Map")
		}
		if m.incomingFor != nil {
			return unsupportedCurrent("Map pointer is reserved by an unfinished replacement")
		}
		if m.property != nil && (m.property != state || m.propertySlot != slot || m.shaderSlot) {
			return unsupportedCurrent("Map pointer already belongs to another physical slot")
		}
	}
	if slot < 2 && (slot >= int(state.normalCapacity) || slot >= len(p.Textures)) {
		return unsupportedCurrent("new texture property has no map slot")
	}
	var old NIFTextureDescriptorRaw
	old.SourceTexture = -1
	if slot < int(state.normalHighWater) {
		if slot >= len(p.Textures) {
			return errors.New("Map replacement lost its physical array")
		}
		old = p.Textures[slot]
		if old.Enabled && old.currentMap == nil {
			return unsupportedCurrent("old Map has no physical constructor")
		}
	}
	if slot < 2 && old.currentMap == incoming.currentMap {

		if slot == 1 {
			p.refreshCurrentTextureFlag(incoming.currentMap != nil)
		}
		return nil
	}
	pending := &currentTextureMapReplacement{slot: slot, old: old, incoming: incoming}
	state.mapReplacement = pending
	if incoming.currentMap != nil {
		incoming.currentMap.incomingFor = pending
	}
	if slot >= 6 {
		within := slot < int(state.normalHighWater)
		if within {
			p.adjustCurrentDecalCount(old.currentMap != nil, incoming.currentMap != nil)
		}

		if slot >= int(state.normalCapacity) {
			state.normalCapacity = uint16(slot + 1)
			for len(p.Textures) < int(state.normalCapacity) {
				p.Textures = append(p.Textures, NIFTextureDescriptorRaw{SourceTexture: -1})
			}
		}
		p.setAtCurrentNormalMap(slot, incoming)
		pending.stored = true
		if !within {
			p.adjustCurrentDecalCount(false, incoming.currentMap != nil)
		}
	}
	return p.FinishCurrentTextureMapReplacement()
}

func (p *NIFTexturingPropertyRaw) shaderMapReplacementState(slot int) (*currentPropertyLifetime, error) {
	state, err := currentTexturingPropertyState(p)
	if err != nil {
		return nil, err
	}
	if state.terminal {
		return nil, unsupportedCurrent("Shader Map replacement reached a terminal property")
	}
	if slot < 0 || slot >= math.MaxUint16 {
		return nil, unsupportedCurrent("Shader Map slot %d exceeds its WORD high-water", slot)
	}
	if state.shaderHighWater > state.shaderCapacity || int(state.shaderCapacity) > len(p.ShaderTextures) ||
		(!state.shaderAllocated && (state.shaderCapacity != 0 || state.shaderCount != 0 || len(p.ShaderTextures) != 0)) {
		return nil, unsupportedCurrent("Shader Map replacement lost its physical bank")
	}
	if slot < int(state.shaderHighWater) {
		old := p.ShaderTextures[slot].Texture
		if old.Enabled && old.currentMap == nil {
			return nil, unsupportedCurrent("old Shader Map has no physical constructor")
		}
	}
	return state, nil
}

func (p *NIFTexturingPropertyRaw) ReplaceCurrentShaderTextureMap(slot int, value *NIFShaderTextureRaw) error {
	state, err := p.shaderMapReplacementState(slot)
	if err != nil {
		return err
	}
	incoming := NIFShaderTextureRaw{Texture: NIFTextureDescriptorRaw{SourceTexture: -1}}
	if value != nil {
		incoming = *value
	}
	if pending := state.mapReplacement; pending != nil {
		if !pending.shader || pending.slot != slot || pending.incoming.currentMap != incoming.Texture.currentMap {
			return unsupportedCurrent("Shader Map replacement must finish its pending callback first")
		}
		return p.FinishCurrentTextureMapReplacement()
	}
	if value != nil {
		m := incoming.Texture.currentMap
		if !incoming.Texture.Enabled || incoming.Texture.sourceObserved || m == nil || m.terminal || m.kind != 2 || incoming.Texture.currentSource == nil {
			return unsupportedCurrent("replacement requires a live physical Shader Map")
		}
		if m.incomingFor != nil {
			return unsupportedCurrent("Shader Map pointer is reserved by an unfinished replacement")
		}
		if m.property != nil && (m.property != state || m.propertySlot != slot || !m.shaderSlot) {
			return unsupportedCurrent("Shader Map pointer already belongs to another physical slot")
		}
	}

	state.shaderAllocated = true
	within := slot < int(state.shaderHighWater)
	if !within && value == nil {
		return nil
	}
	old := NIFTextureDescriptorRaw{SourceTexture: -1}
	if within {
		old = p.ShaderTextures[slot].Texture
	}
	pending := &currentTextureMapReplacement{slot: slot, old: old, incoming: incoming.Texture, shader: true}
	state.mapReplacement = pending
	if incoming.Texture.currentMap != nil {
		incoming.Texture.currentMap.incomingFor = pending
	}
	if slot >= int(state.shaderCapacity) {

		state.shaderCapacity = uint16(slot + 1)
		for len(p.ShaderTextures) < int(state.shaderCapacity) {
			p.ShaderTextures = append(p.ShaderTextures, NIFShaderTextureRaw{Texture: NIFTextureDescriptorRaw{SourceTexture: -1}})
		}
	}
	p.setAtCurrentShaderMap(slot, incoming)
	pending.stored = true
	return p.FinishCurrentTextureMapReplacement()
}

func (p *NIFTexturingPropertyRaw) FinishCurrentTextureMapReplacement() error {
	state, err := currentTexturingPropertyState(p)
	if err != nil {
		return err
	}
	pending := state.mapReplacement
	if pending == nil {
		return nil
	}
	if pending.old.currentMap != nil {
		if err := destroyCurrentTextureMap(&pending.old); err != nil {
			return err
		}
	}
	if !pending.stored {
		if pending.shader {
			return unsupportedCurrent("pending Shader Map replacement lost its SetAt prefix")
		}
		if m := pending.incoming.currentMap; m != nil && m.incomingFor != pending {
			return unsupportedCurrent("pending Map replacement lost its unique incoming allocation")
		}
		p.setAtCurrentNormalMap(pending.slot, pending.incoming)
		pending.stored = true
	}
	if !pending.shader && pending.slot != 0 {
		p.refreshCurrentTextureFlag(pending.incoming.currentMap != nil)
	}
	state.mapReplacement = nil
	return nil
}

func (p *NIFTexturingPropertyRaw) setAtCurrentNormalMap(slot int, value NIFTextureDescriptorRaw) {
	s := p.current
	occupied := value.currentMap != nil
	if slot >= int(s.normalHighWater) {
		s.normalHighWater = uint16(slot + 1)
		if occupied {
			s.normalCount++
		}
	} else {
		old := p.Textures[slot].currentMap != nil
		if occupied && !old {
			s.normalCount++
		} else if !occupied && old {
			s.normalCount--
		}
	}
	p.Textures[slot] = value
	if value.currentMap != nil {
		value.currentMap.property, value.currentMap.propertySlot, value.currentMap.shaderSlot = s, slot, false
		value.currentMap.incomingFor = nil
		value.markDeferredFile()
	}
}

func (p *NIFTexturingPropertyRaw) setAtCurrentShaderMap(slot int, value NIFShaderTextureRaw) {
	s := p.current
	occupied := value.Texture.currentMap != nil
	if slot >= int(s.shaderHighWater) {
		s.shaderHighWater = uint16(slot + 1)
		if occupied {
			s.shaderCount++
		}
	} else {
		old := p.ShaderTextures[slot].Texture.currentMap != nil
		if occupied && !old {
			s.shaderCount++
		} else if !occupied && old {
			s.shaderCount--
		}
	}
	p.ShaderTextures[slot] = value
	if m := value.Texture.currentMap; m != nil {
		m.property, m.propertySlot, m.shaderSlot = s, slot, true
		m.incomingFor = nil
		value.Texture.markDeferredFile()
	}
}

func (p *NIFTexturingPropertyRaw) adjustCurrentDecalCount(old, incoming bool) {
	if old == incoming {
		return
	}
	s := p.current
	var bits uint16
	if incoming {
		bits = (s.flags & 0x0ff0) + 0x10
	} else {
		bits = uint16((uint32(s.flags>>4&0xff) - 1) << 4)
	}
	s.flags = s.flags&0xf00f | bits
	s.flagsKnown = s.flagsKnown&0xf00f | 0x0ff0 | bits
}

func (p *NIFTexturingPropertyRaw) refreshCurrentTextureFlag(nonNull bool) {
	s := p.current
	s.flags &^= 1
	s.flagsKnown |= 1
	if nonNull {
		s.flags |= 1
		return
	}
	for n := 1; n < int(s.normalHighWater); n++ {
		if p.Textures[n].currentMap != nil {
			s.flags |= 1
			return
		}
	}
}

func (p *NIFTexturingPropertyRaw) CurrentTextureFlags() (uint16, uint16, error) {
	s, err := currentTexturingPropertyState(p)
	if err != nil {
		return 0, 0, err
	}
	return s.flags, s.flagsKnown, nil
}
