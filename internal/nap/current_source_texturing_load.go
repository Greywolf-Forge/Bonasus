// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"math"
)

func (r *nifRecordReader) readTexturingPayload(p *NIFTexturingPropertyRaw) (NIFTexturingPropertyRaw, error) {
	f := nifFields{r: r}
	var raw NIFTexturingPropertyRaw
	if r.version < 0x0a000102 {
		raw.LegacyFlags = f.half()
	}
	raw.ApplyMode = f.word()
	f.sourceStep(func() error {
		if p != nil {
			mode := raw.ApplyMode
			if mode == 3 || mode == 4 {
				mode = 2
			}
			p.current.flags = p.current.flags&0xfff1 | uint16(mode<<1)
			p.current.flagsKnown = p.current.flagsKnown&0xfff1 | 0x000e | uint16(mode<<1)
			p.ApplyMode = uint32(p.current.flags >> 1 & 7)
		}
		return nil
	})
	count := f.word()
	f.sourceStep(func() error {
		if p == nil {
			return nil
		}
		if count > math.MaxUint16 {
			return unsupportedCurrent("SOURCE normal Map count exceeds its physical WORD array")
		}

		p.current.normalCapacity = uint16(count)
		p.current.normalCount = 0
		if p.current.normalHighWater > uint16(count) {
			p.current.normalHighWater = uint16(count)
		}
		p.Textures = make([]NIFTextureDescriptorRaw, int(count))
		return nil
	})
	for n := uint32(0); n < count && f.err == nil; n++ {
		index := n
		if r.version < 0x0303000d && n >= 5 {
			index++
		}
		kind := uint8(0)
		if r.version >= 0x0303000d && n == 5 {
			kind = 1
		}
		d, live := f.readSourceMap(fmt.Sprintf("texture[%d]", n), kind, p)
		raw.Textures = append(raw.Textures, d)
		if kind == 1 && d.Enabled {

			luma := NIFVec2{X: 1}
			matrix := NIFVec4{X: .5, W: .5}
			for j, dst := range []*float32{&luma.X, &luma.Y, &matrix.X, &matrix.Y, &matrix.Z, &matrix.W} {
				v := f.float()
				f.sourceStep(func() error {
					*dst = v
					if live != nil {
						live.currentMap.bumpPrefix = uint8(j + 1)
						live.currentMap.bumpLuma = luma
						live.currentMap.bumpMatrix = matrix
					}
					return nil
				})
			}
			raw.EnvMapLumaBias, raw.BumpMapMatrix = luma, matrix
		}
		f.sourceStep(func() error {
			if p != nil {
				if index >= math.MaxUint16 {
					return unsupportedCurrent("SOURCE Map SetAt exceeds its WORD high-water")
				}
				for len(p.Textures) <= int(index) {
					p.Textures = append(p.Textures, NIFTextureDescriptorRaw{})
				}
				p.current.normalCapacity = uint16(len(p.Textures))
				if live != nil {
					p.Textures[index] = *live
					p.current.normalCount++
					live.currentMap.property, live.currentMap.propertySlot = p.current, int(index)
				} else {
					p.Textures[index] = NIFTextureDescriptorRaw{SourceTexture: -1}
				}
				if p.current.normalHighWater <= uint16(index) {
					p.current.normalHighWater = uint16(index + 1)
				}
				if kind == 1 && live != nil {
					p.EnvMapLumaBias = live.currentMap.bumpLuma
					p.BumpMapMatrix = live.currentMap.bumpMatrix
				}
				p.current.pendingMap = nil
			}
			return nil
		})
	}
	if r.version >= 0x05000011 && f.err == nil {
		count = f.word()
		f.sourceStep(func() error {
			if p != nil && count != 0 {
				p.current.shaderAllocated = true
			}
			return nil
		})
		for n := uint32(0); n < count && f.err == nil; n++ {
			d, live := f.readSourceMap(fmt.Sprintf("shader-texture[%d]", n), 2, p)
			v := NIFShaderTextureRaw{Texture: d}
			if d.Enabled {
				v.ShaderID = f.word()
			}
			raw.ShaderTextures = append(raw.ShaderTextures, v)
			f.sourceStep(func() error {
				if p != nil {
					if n >= math.MaxUint16 {
						return unsupportedCurrent("SOURCE Shader Map SetAt exceeds its WORD high-water")
					}
					physical := NIFShaderTextureRaw{ShaderID: v.ShaderID}
					if live != nil {
						physical.Texture = *live
						p.current.shaderCount++
						live.currentMap.property, live.currentMap.propertySlot, live.currentMap.shaderSlot = p.current, int(n), true
					} else {
						physical.Texture.SourceTexture = -1
					}
					p.ShaderTextures = append(p.ShaderTextures, physical)
					p.current.shaderCapacity = uint16(len(p.ShaderTextures))
					p.current.shaderHighWater = p.current.shaderCapacity
					p.current.pendingMap = nil
				}
				return nil
			})
		}
	}
	f.sourceStep(func() error {
		if p != nil {
			p.current.flags &^= 1
			for n := 1; n < int(p.current.normalHighWater); n++ {
				if p.Textures[n].currentMap != nil {
					p.current.flags |= 1
					break
				}
			}
		}
		return nil
	})
	return raw, f.err
}

func (f *nifFields) readSourceMap(role string, kind uint8, p *NIFTexturingPropertyRaw) (NIFTextureDescriptorRaw, *NIFTextureDescriptorRaw) {
	raw := NIFTextureDescriptorRaw{SourceTexture: -1}
	if kind != 2 && f.r.version < 0x04010000 {
		raw.Enabled = f.word() != 0
	} else {
		raw.Enabled = f.byte() != 0
	}
	if f.err != nil || !raw.Enabled {
		return raw, nil
	}
	var live *NIFTextureDescriptorRaw
	if p != nil {
		v := newCurrentSourceTextureMap(kind)
		live = &v
		p.current.pendingMap = live
		if kind == 1 {
			live.currentMap.bumpLuma = NIFVec2{X: 1}
			live.currentMap.bumpMatrix = NIFVec4{X: .5, W: .5}
		}
	}
	raw.SourceTexture = f.ref(role + ".source")
	f.sourceStep(func() error {
		if live != nil {
			live.SourceTexture = raw.SourceTexture
		}
		return nil
	})
	raw.Clamp = f.word()
	f.sourceStep(func() error {
		if live != nil {
			s := live.currentMap
			s.flags = s.flags&0xfff0 | uint16(raw.Clamp)
			s.flagsKnown = s.flagsKnown&0xfff0 | 0xf | uint16(raw.Clamp)
			live.Clamp = uint32(s.flags & 15)
			live.Filter = uint32(s.flags >> 4 & 31)
		}
		return nil
	})
	raw.Filter = f.word()
	f.sourceStep(func() error {
		if live != nil {
			s := live.currentMap
			s.flags = s.flags&0xfe0f | uint16(raw.Filter<<4)
			s.flagsKnown = s.flagsKnown&0xfe0f | 0x1f0 | uint16(raw.Filter<<4)
			live.Filter = uint32(s.flags >> 4 & 31)
			live.Clamp = uint32(s.flags & 15)
			live.Filter = uint32(s.flags >> 4 & 31)
		}
		return nil
	})
	raw.UVSet = f.word()
	f.sourceStep(func() error {
		if live != nil {
			live.UVSet = raw.UVSet
		}
		return nil
	})
	if f.r.version < 0x0a030004 {
		raw.LegacyPS2[0] = f.half()
		raw.LegacyPS2[1] = f.half()
	}
	if f.r.version < 0x04010010 {
		raw.LegacyUnknown = f.half()
	}
	if f.r.version >= 0x0a00010a {
		raw.HasTransform = f.byte() == 1
		f.sourceStep(func() error {
			if live != nil && raw.HasTransform {
				live.HasTransform = true
				loadCurrentTextureTransform(&live.Transform)
				live.Transform.bindCurrentTextureOwner(live.currentMap)
			}
			return nil
		})
		if raw.HasTransform {
			for _, dst := range []*float32{&raw.Transform.Offset.X, &raw.Transform.Offset.Y, &raw.Transform.Scale.X, &raw.Transform.Scale.Y, &raw.Transform.Rotation} {
				v := f.float()
				f.sourceStep(func() error {
					*dst = v
					if live != nil {
						live.Transform.loadCurrentTextureParameters(raw.Transform)
					}
					return nil
				})
			}
			raw.Transform.Method = f.word()
			f.sourceStep(func() error {
				if live != nil {
					live.Transform.loadCurrentTextureParameters(raw.Transform)
				}
				return nil
			})
			raw.Transform.Origin.X = f.float()
			f.sourceStep(func() error {
				if live != nil {
					live.Transform.loadCurrentTextureParameters(raw.Transform)
				}
				return nil
			})
			raw.Transform.Origin.Y = f.float()
			f.sourceStep(func() error {
				if live != nil {
					live.Transform.loadCurrentTextureParameters(raw.Transform)
				}
				return nil
			})
		}
	}
	return raw, live
}
