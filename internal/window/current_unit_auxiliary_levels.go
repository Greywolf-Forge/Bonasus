//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

func (p *currentUnitProgram) currentMaterialBase() *currentUnitProgram {
	if p == nil {
		return nil
	}
	if p.materialBase != nil {
		return p.materialBase
	}
	return p
}

func retainCurrentUnitPartProgram(selected, existing *currentUnitProgram) *currentUnitProgram {
	if selected != nil && existing != nil && selected.sourceClipped == existing.sourceClipped && selected.immediatePose == existing.immediatePose && selected.skinless == existing.skinless && selected.currentMaterialBase() == existing.currentMaterialBase() {
		return existing
	}
	return selected
}

func currentUnitAuxiliarySampler(parameter int) (int, string, error) {
	switch parameter {
	case 18:
		return 0, "unit_gloss", nil
	case 17:
		return 1, "unit_decal", nil
	case 19:
		return 2, "unit_environment", nil
	default:
		return 0, "", errors.New("Unit auxiliary sampler has no qualified descriptor")
	}
}

func (p *currentUnitProgram) auxiliaryMipCode(levels [3]int) (string, error) {
	base := p.currentMaterialBase()
	if base == nil {
		return "", errors.New("Unit auxiliary mips have no material root")
	}
	if base.symbol != nil {
		return currentSymbolMipCode(base.symbol.raster, levels)
	}
	if base.mechFixed != nil {
		if levels[2] != 0 {
			return "", unboundCurrentMechNonShader("has no third contributing sampler")
		}
		code := base.code
		for index, name := range [...]string{"mech_detail", "mech_decal"} {
			if levels[index] < 0 {
				return "", errors.New("MechNonShader authored mip count is negative")
			}
			code = spatialMipLevels(code, levels[index], 0, 2, name, name, "repeat_enable")
		}
		return code, nil
	}
	code := base.code
	for index, name := range [...]string{"unit_gloss", "unit_decal", "unit_environment"} {
		if levels[index] < 0 {
			return "", errors.New("Unit auxiliary mip count is negative")
		}
		code = spatialMipLevels(code, levels[index], 0, 2, name, name, "repeat_enable")
	}
	return code, nil
}

func (p *currentUnitProgram) selectAuxiliaryMipProgram(levels [3]int) (*currentUnitProgram, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	base := p.currentMaterialBase()
	if base.pool != p.pool || base.materialBase != nil ||
		(base.symbol == nil && base.mechFixed == nil && (base.rawSkin == nil || !base.rawSkin.mech || !base.hasMaterialKey)) {
		return nil, &nap.UnsupportedCurrent{Operation: "authored mips require the actual retained Mech or Symbol material root"}
	}
	if err := base.check(); err != nil {
		return nil, err
	}
	if p.auxiliaryMipLevels == levels {
		return p, nil
	}
	for _, retained := range p.pool.unitPrograms {
		if retained.sourceClipped == p.sourceClipped && retained.immediatePose == p.immediatePose && retained.skinless == p.skinless && retained.currentMaterialBase() == base && retained.auxiliaryMipLevels == levels {
			if err := retained.check(); err != nil {
				return nil, err
			}
			return retained, nil
		}
	}
	code, err := base.auxiliaryMipCode(levels)
	if err == nil && p.sourceClipped {
		code, err = base.clippedUnitCode(code)
	}
	if err == nil && p.skinless {
		code, err = skinlessCode(code)
	}
	if err != nil {
		return nil, err
	}
	program := &currentUnitProgram{
		pool: base.pool, rawSkin: base.rawSkin, symbol: base.symbol, mechFixed: base.mechFixed, source: base.source, shader: base.shader,
		team: base.team, texture: base.texture, materialKey: base.materialKey,
		hasMaterialKey: base.hasMaterialKey, code: code,
		sourceClipped: p.sourceClipped, immediatePose: p.immediatePose, skinless: p.skinless, materialBase: base, auxiliaryMipLevels: levels,
	}

	if err := program.retainNative(); err != nil {
		return nil, err
	}
	return program, nil
}

func (p *currentUnitProgram) bindCurrentUnitAuxiliarySampler(part *spatialPart, parameter int, texture cachedTexture) error {
	index, name, err := currentUnitAuxiliarySampler(parameter)
	if p != nil && p.mechFixed != nil {
		index = parameter - 16
		if index < 0 || index >= 2 {
			return unboundCurrentMechNonShader("authored mips require reached descriptor16/17")
		}
		name, err = [...]string{"mech_detail", "mech_decal"}[index], nil
	}
	if p != nil && p.symbol != nil {
		index = parameter - 5
		if index < 0 || index >= 3 {
			return unboundCurrentSymbol("authored mips require a reached contributing descriptor5..7")
		}
		name, err = [...]string{"symbol_yield0", "symbol_yield1", "symbol_yield2"}[index], nil
		if len(texture.levels) > 1 || len(texture.levels) == 1 && texture.mipCount != 2 {
			return unboundCurrentSymbol("authored partial sampler requires exactly two retained levels")
		}
	}
	if err != nil {
		return err
	}
	if p == nil || part == nil || part.currentProgram != p {
		return errors.New("Unit auxiliary sampler lost its current material program")
	}
	if texture.ref == nil {
		return &nap.UnsupportedCurrent{Operation: "named native sampler reached an actual NULL effect texture"}
	}
	bound := &part.currentAuxiliaryMipBindings[index]
	if *bound < 0 {
		return errors.New("Unit auxiliary sampler lost its retained binding count")
	}
	levels := p.auxiliaryMipLevels
	levels[index] = len(texture.levels)
	program, err := p.selectAuxiliaryMipProgram(levels)
	if err != nil {
		return err
	}
	if program != p {
		if err := program.rebindCurrentUnitPart(part); err != nil {
			return err
		}
	}
	if err := bindSpatialMaterialTextureLevel(part, part.material, name, texture.ref); err != nil {
		return err
	}
	for i, level := range texture.levels {
		if err := bindSpatialMaterialTextureLevel(part, part.material, fmt.Sprintf("%s_mip_%d", name, i+1), level); err != nil {
			return err
		}

		*bound = max(*bound, i+1)
	}
	for *bound > len(texture.levels) {
		if err := clearSpatialMaterialTexture(part, part.material, fmt.Sprintf("%s_mip_%d", name, *bound)); err != nil {
			return err
		}
		*bound -= 1
	}
	return nil
}
