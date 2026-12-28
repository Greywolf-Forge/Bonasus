// SPDX-License-Identifier: MIT
package nap

import "slices"

type currentUnitPropertyObservation struct {
	kind                          string
	flags, flagsKnown             uint16
	fogDepth                      float32
	fogColor                      NIFVec3
	stencilReference, stencilMask uint32
	material                      *NIFMaterialPropertyRaw
	materialRevision              uint32
	alpha                         *NIFAlphaPropertyRaw
	texturing                     *NIFTexturingPropertyRaw
}

type currentPropertyObservationMemo struct {
	physical map[*currentPropertyLifetime]*currentUnitPropertyObservation
	observed map[*currentUnitPropertyObservation]*currentUnitPropertyObservation
	textures *currentSourceTextureMemo
	draw     *drawPropertyMemo
	reached  map[*currentReachedProperties]*currentReachedProperties
}

func (m *currentPropertyObservationMemo) copy(value currentUnitPropertyObservation, prev *currentUnitPropertyObservation) (*currentUnitPropertyObservation, error) {
	var rows []NIFTextureDescriptorRaw
	if t := value.texturing; t != nil && m.draw != nil {
		var err error
		rows, err = snapshotDrawMaps(t.Textures, m.draw.maps, m.textures)
		if err != nil {
			return nil, err
		}
	}
	if prev != nil && sameDrawProperty(value, prev, rows) {
		return prev, nil
	}
	out := value
	if value.material != nil {
		v := *value.material
		v.current = nil
		out.material = &v
	}
	if value.alpha != nil {
		v := *value.alpha
		v.current = nil
		out.alpha = &v
	}
	if value.texturing != nil {
		v := *value.texturing
		v.ShaderTextures = slices.Clone(value.texturing.ShaderTextures)
		if m.draw != nil {
			v.Textures = rows
			v.current = nil
			if err := snapshotShaderTextureSources(&v, m.textures); err != nil {
				return nil, err
			}
		} else {
			v.Textures = slices.Clone(v.Textures)
			if err := snapshotTexturePropertySources(&v, m.textures); err != nil {
				return nil, err
			}
		}
		out.texturing = &v
	}
	return &out, nil
}

func (m *currentPropertyObservationMemo) capture(ref currentUnitPropertyRef) (*currentUnitPropertyObservation, error) {
	if p := ref.physicalProperty(); p != nil {
		if p.terminal || p.retired {
			return nil, unsupportedCurrent("property observation reached a terminal physical owner")
		}
		if m.textures != nil && m.textures.knownMapPixels && (p.mapReplacement != nil || p.pendingMap != nil) {
			return nil, unsupportedCurrent("known Map publication cannot overtake an unfinished property call")
		}
		var prev *currentUnitPropertyObservation
		if d := m.draw; d != nil {
			for i, owner := range d.owners[:d.n] {
				if owner == p {
					return d.values[i], nil
				}
			}
			if d.n < len(d.owners) {
				prev = d.previous[d.n]
			}
		}
		if seen := m.physical[p]; seen != nil {
			return seen, nil
		}
		value, err := m.copy(currentUnitPropertyObservation{kind: p.kind,
			material: p.material, materialRevision: p.materialRevision, alpha: p.alpha, texturing: p.texturing,
			flags: p.flags, flagsKnown: p.flagsKnown, fogDepth: p.fogDepth, fogColor: p.fogColor,
			stencilReference: p.stencilReference, stencilMask: p.stencilMask}, prev)
		if err != nil {
			return nil, err
		}
		if d := m.draw; d != nil && d.n < len(d.owners) {
			d.owners[d.n], d.values[d.n] = p, value
			d.n++
			return value, nil
		}
		if m.physical == nil {
			m.physical = make(map[*currentPropertyLifetime]*currentUnitPropertyObservation)
		}
		m.physical[p] = value
		return value, nil
	}
	if old := ref.observation; old != nil {
		if seen := m.observed[old]; seen != nil {
			return seen, nil
		}
		value, err := m.copy(*old, nil)
		if err != nil {
			return nil, err
		}
		if m.observed == nil {
			m.observed = make(map[*currentUnitPropertyObservation]*currentUnitPropertyObservation)
		}
		m.observed[old] = value
		return value, nil
	}
	return nil, nil
}

func (r currentUnitPropertyRef) propertyFlagObservation() (currentUnitPropertyObservation, error) {
	if r.observation != nil {
		return *r.observation, nil
	}
	if p := r.physicalProperty(); p != nil {
		if p.terminal || p.retired {
			return currentUnitPropertyObservation{}, unsupportedCurrent("property flags reached a terminal physical owner")
		}
		return currentUnitPropertyObservation{kind: p.kind, flags: p.flags, flagsKnown: p.flagsKnown,
			stencilReference: p.stencilReference, stencilMask: p.stencilMask}, nil
	}
	return currentUnitPropertyObservation{}, unsupportedCurrent("property flags have no retained physical value")
}

func (r currentUnitPropertyRef) defaultRasterPayload() (*NIFPropertyRaw, error) {
	value, err := r.defaultRasterValue()
	if err != nil {
		return nil, err
	}
	return &value, nil
}

func (r currentUnitPropertyRef) defaultRasterValue() (NIFPropertyRaw, error) {
	value, err := r.propertyFlagObservation()
	if err != nil {
		return NIFPropertyRaw{}, err
	}
	out := NIFPropertyRaw{Type: value.kind}
	switch value.kind {
	case "NiSpecularProperty":
		if value.flagsKnown != 0xffff {
			return NIFPropertyRaw{}, unsupportedCurrent("default Specular flags are incomplete")
		}
		out.Specular = &NIFSpecularPropertyRaw{Flags: value.flags}
	case "NiZBufferProperty":
		if value.flagsKnown != 0xffff {
			return NIFPropertyRaw{}, unsupportedCurrent("default ZBuffer flags are incomplete")
		}
		out.ZBuffer = &NIFZBufferPropertyRaw{Flags: value.flags, TestFunction: uint32(value.flags>>2) & 7}
	case "NiStencilProperty":
		if value.flagsKnown&0x7fff != 0x7fff {
			return NIFPropertyRaw{}, unsupportedCurrent("default Stencil semantic fields are incomplete")
		}

		flags := uint32(value.flags)
		out.Stencil = &NIFStencilPropertyRaw{Enabled: flags&1 != 0,
			TestFunction: flags >> 1 & 7, FailAction: flags >> 4 & 7,
			ZFailAction: flags >> 7 & 7, PassAction: flags >> 10 & 7, DrawMode: flags >> 13 & 3,
			StencilRef: value.stencilReference, StencilMask: value.stencilMask}
	default:
		return NIFPropertyRaw{}, unsupportedCurrent("default raster projection for %s is not qualified", value.kind)
	}
	return out, nil
}
