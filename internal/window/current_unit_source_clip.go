//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"strings"

	"bonasusx5/internal/nap"
)

func (p *currentUnitProgram) sourceClipProgram(clip currentSourcePrimitiveClip) (*currentUnitProgram, error) {
	base := p.currentMaterialBase()
	if err := base.check(); err != nil {
		return nil, err
	}
	if (base.mechFixed == nil && base.rawSkin == nil && base.flag == nil) || base.sourceClipped {
		return nil, errors.New("source clip requires the actual selected Skin program")
	}
	if err := clip.validate(); err != nil {
		return nil, err
	}
	code, err := base.clippedUnitCode(base.code)
	if err != nil {
		return nil, err
	}
	return base.targetSkinProgram(code, true, false)
}

func (base *currentUnitProgram) targetSkinProgram(code string, clipped, skinless bool) (*currentUnitProgram, error) {
	for _, retained := range base.pool.unitPrograms {
		if retained.sourceClipped == clipped && retained.immediatePose == !clipped && retained.skinless == skinless && retained.materialBase == base && retained.auxiliaryMipLevels == ([3]int{}) {
			if err := retained.check(); err != nil {
				return nil, err
			}
			if retained.code != code {
				return nil, errors.New("retained Skin target changed its program")
			}
			return retained, nil
		}
	}
	selected := &currentUnitProgram{
		pool: base.pool, source: base.source, shader: base.shader,
		mechFixed: base.mechFixed, rawSkin: base.rawSkin, flag: base.flag, factoryTechnique: base.factoryTechnique,
		team: base.team, texture: base.texture, code: code,
		materialKey: base.materialKey, hasMaterialKey: base.hasMaterialKey,
		materialBase: base, sourceClipped: clipped, immediatePose: !clipped, skinless: skinless,
	}
	if err := selected.retainNative(); err != nil {
		return nil, err
	}
	return selected, nil
}

func (p *currentUnitProgram) skinlessProgram() (*currentUnitProgram, error) {
	if p.skinless {
		return p, nil
	}
	if p.rawSkin == nil {
		return nil, errors.New("skinless draw requires the selected raw Skin program")
	}
	code, err := skinlessCode(p.code)
	if err != nil {
		return nil, err
	}
	return p.currentMaterialBase().targetSkinProgram(code, p.sourceClipped, true)
}

func skinlessCode(code string) (string, error) {
	for _, stream := range [][2]string{{"CUSTOM3.zyxw", "vec4(0.)"}, {"vec4(CUSTOM1.xyz, 0.)", "vec4(0.)"}} {
		if strings.Count(code, stream[0]) != 1 {
			return "", &nap.UnsupportedCurrent{Operation: "skinless draw found another weight or index reader"}
		}
		code = strings.Replace(code, stream[0], stream[1], 1)
	}
	return code, nil
}

func (base *currentUnitProgram) clippedUnitCode(code string) (string, error) {
	if base.mechFixed != nil || base.flag != nil {
		return currentSourceClipProgram(code)
	}
	return currentSourceClipProgramAfter(code, currentSourceSkinPosition)
}
