//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (l *Land) publishCurrentMechNonShaderMaterial(pose *nap.Pose, shape *nap.RestShape, part *spatialPart,
	program *currentUnitProgram, report *UnitFigureReport, parameters *nap.CurrentShaderParameterObservation) error {
	if l == nil || l.window == nil || pose == nil || shape == nil || part == nil ||
		program == nil || program.mechFixed == nil || parameters == nil || part.currentProgram != program || part.material == nil || part.mesh == nil {
		return errors.New("MechNonShader material lost its reached pose/program/material")
	}
	return l.window.publishFixedMech(report, shape, part, program, func(t *nap.CurrentShaderTechnique, i int) (nap.CurrentShaderParameterSnapshot, error) {
		return parameters.ParameterSnapshot(pose, int(shape.Object), t, i)
	})
}

func (w *Window) publishFixedMech(report *UnitFigureReport, shape *nap.RestShape, part *spatialPart, program *currentUnitProgram, read func(*nap.CurrentShaderTechnique, int) (nap.CurrentShaderParameterSnapshot, error)) error {
	if err := program.check(); err != nil {
		return err
	}
	if program.pool.w != w {
		return errors.New("MechNonShader material belongs to another Window")
	}
	state := w.OrdinaryLightingState()
	if !state.DeviceFogObserved || state.DeviceFogEnabled {
		return unboundCurrentMechNonShader("requires its reached inherited fog-off boundary")
	}
	technique := program.mechFixed.selection.Technique
	s := scene{w: w}
	for _, parameter := range [...]int{11, 14} {
		value, err := read(technique, parameter)
		if err != nil {
			return err
		}
		if err := currentMechNonShaderParameterValue(parameter, value, func(name string, words [4]uint32) error {
			part.currentParameter(&s, name, vec4FromWords(words))
			return s.err
		}); err != nil {
			return err
		}
	}
	return bindCurrentUnitMechTextures(false, shape.Alpha,
		func(parameter, slot int) error {
			return program.pool.setShapeTexture(report, technique, parameter, shape, slot, false)
		},
		func(function int, reference float64) error {
			if err := program.prepareSelectedBind(technique); err != nil {
				return err
			}
			part.currentParameter(&s, "unit_alpha_func", function)
			part.currentParameter(&s, "unit_alpha_ref", reference)
			return s.err
		},
		func(parameter int) error {
			if err := w.requireCurrentSamplerSRGB(uint32(parameter-16), 0); err != nil {
				return err
			}
			texture, err := program.pool.currentUnitMechTextureValue(technique, parameter)
			if err != nil {
				return err
			}
			if texture, err = w.sampledTexture(texture); err != nil {
				return err
			}
			if err := program.bindCurrentUnitAuxiliarySampler(part, parameter, texture); err != nil {
				return err
			}

			program = part.currentProgram
			if parameter == 16 {
				program.texture = texture
				program.currentMaterialBase().texture = texture
			}
			return nil
		})
}
