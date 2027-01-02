//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

type currentUnitMaterialReader interface {
	Material() (nap.CurrentMaterialState, bool, error)
	MapMetadata(int) (nap.CurrentShaderDrawMapMetadata, bool, error)
	Raster() (nap.CurrentShaderDrawRasterState, error)
	Alpha() (nap.NIFAlphaPropertyRaw, bool, error)
	DrawSourceTexture(int, nap.CurrentDrawTextureReceiver) (*nap.CurrentSourceTextureObservation, bool, error)
}

type currentUnitMaterialValues struct {
	key     currentUnitMaterialKey
	texture cachedTexture
	alpha   *nap.NIFAlphaPropertyRaw
	depth   *nap.NIFZBufferPropertyRaw
}

func (p *currentUnitProgram) materialInputsFrom(reader currentUnitMaterialReader, baseSlot int) (out currentUnitMaterialValues, err error) {
	material, present, err := reader.Material()
	if err != nil {
		return out, err
	}
	if present {
		if err := p.materialFade(material.Value.Alpha); err != nil {
			return out, err
		}
	}
	if !present {
		return out, errors.New("Unit named program lacks current Material/BASE")
	}
	mapping, texturing, err := reader.MapMetadata(baseSlot)
	if err != nil {
		return out, err
	}
	if !texturing {
		return out, errors.New("Unit named program lacks current Material/BASE")
	}
	if !p.admitsBaseMap(baseSlot, mapping.Enabled, mapping.HasTransform, mapping.UVSet) {
		return out, &nap.UnsupportedCurrent{Operation: fmt.Sprintf("Unit named BASE requires its qualified untransformed source binding (slot=%d enabled=%t transform=%t)", baseSlot, mapping.Enabled, mapping.HasTransform)}
	}
	values, err := reader.Raster()
	if err != nil {
		return out, err
	}
	var stencil *nap.NIFStencilPropertyRaw
	if values.DepthPresent {
		out.depth = &nap.NIFZBufferPropertyRaw{Flags: values.DepthFlags, TestFunction: values.DepthTestFunction}
	}
	if values.StencilPresent {
		stencil = &values.Stencil
	}
	raster, err := spatialBodyRasterValues(out.depth, stencil, false)
	if err != nil {
		return out, err
	}
	alpha, present, err := reader.Alpha()
	if err != nil {
		return out, err
	}
	if present {
		out.alpha = &alpha
	}
	mode, blend, err := spatialBlend(out.alpha)
	if err != nil {
		return out, err
	}
	if mapping.Enabled {
		source, known, err := reader.DrawSourceTexture(baseSlot, p.pool)
		if err != nil {
			return out, err
		}
		out.texture, err = p.pool.currentUnitTextureObservation(source, known)
		if err != nil {
			return out, err
		}
	}
	out.texture, err = p.resolveBaseTexture(baseSlot, out.texture)
	if err != nil {
		return out, err
	}
	out.key = p.codegenKeyValues(out.alpha, out.texture, raster, mode, blend)
	return out, nil
}

func (p *GeometryResidency) selectCurrentUnitMechProgram(source, shader string, execution nap.CurrentGeometryTextureExecution, profile *currentUnitRawSkinProgram) (*currentUnitProgram, error) {
	if profile == nil || !profile.mech {
		return nil, &nap.UnsupportedCurrent{Operation: "Mech material requires its qualified selected stage profile"}
	}
	selection := profile.selection
	for _, retained := range p.unitPrograms {
		if !retained.sourceClipped && retained.rawSkin != nil && retained.rawSkin.mech && retained.rawSkin.selection == selection && retained.source == source && retained.shader == shader {
			if err := retained.check(); err != nil {
				return nil, err
			}
			values, err := retained.materialInputsFrom(execution, 2)
			if err != nil {
				return retained, err
			}
			if !retained.hasMaterialKey {
				return retained, &nap.UnsupportedCurrent{Operation: "Unit current sampler/raster changed beyond its retained program selection"}
			}
			if values.key == retained.materialKey && values.texture.sameUpload(retained.texture) {
				return retained, nil
			}
		}
	}
	program := &currentUnitProgram{pool: p, source: source, shader: shader, team: profile.team, rawSkin: profile}
	values, err := program.materialInputsFrom(execution, 2)
	if err != nil {
		return nil, err
	}
	program.code = program.materialCode(values.key, values.texture, values.alpha, values.depth)
	program.texture = values.texture
	if err := program.retainNative(); err != nil {
		return nil, err
	}
	program.materialKey, program.hasMaterialKey = values.key, true
	return program, nil
}

func currentUnitAlphaTestValues(alpha *nap.NIFAlphaPropertyRaw) (int, float64) {
	if alpha != nil && alpha.Flags&0x200 != 0 {
		return int(alpha.Flags >> 10 & 7), float64(alpha.Threshold) / 255
	}
	return 0, 0
}

func (p *currentUnitProgram) admitsBaseMap(slot int, enabled, transformed bool, uv uint32) bool {

	if !enabled {
		return !transformed && slot == 2 && p.rawSkin != nil && p.rawSkin.mech
	}
	return !transformed || (uv == 0 && p.rawSkin != nil && ((slot == 0 && p.rawSkin.directBaseUV) || (slot == 2 && p.rawSkin.mech)))
}

func (p *currentUnitProgram) resolveBaseTexture(slot int, texture cachedTexture) (cachedTexture, error) {
	if texture.ref != nil {
		return texture, nil
	}
	if slot != 2 || p.rawSkin == nil || !p.rawSkin.mech || p.rawSkin.selection.Technique == nil {
		return cachedTexture{}, &nap.UnsupportedCurrent{Operation: "Unit candidate reached an actual NULL BASE texture without a retained effect slot"}
	}
	value, err := p.pool.currentUnitMechTextureValue(p.rawSkin.selection.Technique, 16)
	if err != nil {
		return cachedTexture{}, err
	}
	return p.pool.w.sampledTexture(value)
}
