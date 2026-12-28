//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
)

func (l *Land) publishCurrentSymbolMaterial(row *nap.CurrentNamedRigidDrawObservation, shape *nap.RestShape, part *spatialPart, program *currentUnitProgram, descriptorResult func(int, uint32)) error {
	if row == nil || shape == nil || part == nil || program == nil || program.symbol == nil ||
		part.currentProgram != program || part.mesh == nil || part.material == nil {
		return errors.New("Symbol material lacks its reached row/program/material")
	}
	if err := program.check(); err != nil {
		return err
	}
	if program.pool.w != l.window {
		return errors.New("Symbol material belongs to another Window")
	}
	selection, selected, err := row.GeometryShaderSelection()
	if err != nil {
		return err
	}
	if !selected || selection != program.symbol.selection {
		return unboundCurrentSymbol("material changed its captured BC selection")
	}
	if err := program.validateSymbol(row.Occurrence().Source, shape); err != nil {
		return err
	}
	state := l.window.OrdinaryLightingState()
	if !state.DeviceFogObserved || state.DeviceFogEnabled {
		return unboundCurrentSymbol("requires its observed inherited fog-off boundary")
	}
	s := scene{w: l.window}
	for parameter := 0; parameter < 5; parameter++ {
		value, err := row.ShaderParameterSnapshot(selection.Technique, parameter)
		if err != nil {
			return err
		}
		if err := currentSymbolParameterValue(parameter, value, func(name string, words []uint32) error {
			switch len(words) {
			case 3:
				part.currentParameter(&s, name, vec3{math.Float32frombits(words[0]), math.Float32frombits(words[1]), math.Float32frombits(words[2])})
			case 4:
				part.currentParameter(&s, name, vec4FromWords([4]uint32(words)))
			default:
				return errors.New("Symbol material numeric upload has an invalid extent")
			}
			return s.err
		}); err != nil {
			return err
		}
	}
	for parameter := 5; parameter <= 8; parameter++ {
		result, err := program.pool.setCurrentSymbolTexture(selection.Technique, parameter, shape)
		if err != nil {
			return err
		}
		if result != 0 {
			descriptorResult(parameter, result)
		}
	}
	if err := program.prepareSelectedBind(selection.Technique); err != nil {
		return err
	}
	for sampler, name := range [...]string{"symbol_yield0", "symbol_yield1", "symbol_yield2", "symbol_fog"} {
		if err := l.window.requireCurrentSamplerSRGB(uint32(sampler), 0); err != nil {
			return err
		}
		texture, err := program.pool.currentUnitMechTextureValue(selection.Technique, 5+sampler)
		if err != nil {
			return err
		}
		if sampler < 3 {

			if texture, err = l.window.sampledTexture(texture); err != nil {
				return err
			}
		}
		if texture.ref == nil {
			if err := clearSpatialMaterialTexture(part, part.material, name); err != nil {
				return err
			}
		} else if sampler < 3 {

			if err := program.bindCurrentUnitAuxiliarySampler(part, 5+sampler, texture); err != nil {
				return err
			}
			program = part.currentProgram
		} else {

			if err := bindSpatialMaterialTextureLevel(part, part.material, name, texture.ref); err != nil {
				return err
			}
		}
		if sampler == 0 {
			program.texture = texture
			program.currentMaterialBase().texture = texture
		}
	}
	return nil
}

func (p *GeometryResidency) setCurrentSymbolTexture(technique *nap.CurrentShaderTechnique, parameter int, shape *nap.RestShape) (uint32, error) {
	if err := p.CheckShaderTextureAccess(technique); err != nil {
		return 0, err
	}
	if parameter < 5 || parameter > 8 || shape == nil {
		return 0, errors.New("Symbol texture descriptor lacks its actual shape or index5..8")
	}
	var source *nap.CurrentSourceTextureObservation
	known := true
	var err error
	if parameter < 8 {
		slot := parameter - 5
		if shape.Texturing != nil && slot < len(shape.Texturing.Textures) && shape.Texturing.Textures[slot].Enabled {
			source, known, err = shape.Texturing.Textures[slot].ObserveCurrentSourceTexture()
		}
	} else {

		if shape.Texturing != nil && len(shape.Texturing.ShaderTextures) > 2 && shape.Texturing.ShaderTextures[2].Texture.Enabled {
			source, known, err = shape.Texturing.ShaderTextures[2].Texture.ObserveCurrentSourceTexture()
		}
	}
	if err != nil {
		return 0, err
	}
	return applyCurrentSymbolTextureDescriptor(source, known,
		func(value *nap.CurrentSourceTextureObservation) (nap.CurrentShaderTextureObject, error) {
			return p.currentSourceTextureLease(value)
		},
		func(value nap.CurrentShaderTextureObject) error { return technique.SetTexture(p, parameter, value) })
}
