//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "unit_mesh.h"
*/
import "C"

import (
	"errors"
	"math"
	"unsafe"

	"bonasusx5/internal/nap"
)

func (w *Window) publishCurrentUnitMechPrefix(operands currentUnitNamedSkinOperands, legacy *nap.CurrentShaderParameterObservation, part *spatialPart, capture *nap.CurrentLightCapture) error {
	program := part.currentProgram
	if err := program.check(); err != nil {
		return err
	}

	light, err := capture.Light()
	if err != nil {
		return err
	}
	if light.Kind != nap.DynamicDirectionalLight {
		return &nap.UnsupportedCurrent{Operation: "Mech program requires its actual physical directional light"}
	}
	if part.currentLight == nil {
		part.currentLight = &currentRigidLight{}
	}
	if _, err := part.currentLight.beginLight(light); err != nil {
		return err
	}

	for parameter := 6; parameter <= 11; parameter++ {
		if parameter == 10 && !program.rawSkin.gloss {
			continue
		}
		started := w.assetStart()
		err := func() error {
			value, err := prepareCurrentUnitMechPrefixParameter(program, operands, legacy, parameter, &w.unitSkinParameters.fx)
			if err != nil {
				return err
			}
			nativeStarted := w.assetStart()
			if value.Rows == 0 {
				names := [...]string{"unit_light_direction", "unit_light_diffuse", "unit_light_ambient"}
				s := scene{w: w}
				s.set(part.material, "set_shader_parameter", names[parameter-6], vec3{math.Float32frombits(value.Vector[0]), math.Float32frombits(value.Vector[1]), math.Float32frombits(value.Vector[2])})
				w.unitDrawWork.NativeSubmit.record(nativeStarted, 12, s.err != nil)
				return s.err
			}
			var failure C.x5_win_error
			var ok C.int
			words := (*C.uint32_t)(unsafe.Pointer(&value.Matrix[0]))
			switch parameter {
			case 9:
				ok = C.x5_unit_mesh_viewproj_rows(part.mesh, words, C.size_t(value.Rows), &failure)
			case 10:
				ok = C.x5_unit_mesh_invview_rows(part.mesh, words, C.size_t(value.Rows), &failure)
			case 11:
				ok = C.x5_unit_mesh_decal_rows(part.mesh, words, C.size_t(value.Rows), &failure)
			default:
				return errors.New("Mech prefix upload lost its descriptor range")
			}
			w.unitDrawWork.NativeSubmit.record(nativeStarted, int(value.Rows)*16, ok == 0)
			if ok == 0 {
				return errors.New(C.GoString(&failure.text[0]))
			}
			return nil
		}()
		w.unitDrawWork.EffectBindInclusive.record(started, 0, err != nil)
		if err != nil {
			return err
		}
	}
	return nil
}

type currentUnitMechGlobalReceiver struct {
	*nap.CurrentShaderTechnique
	operands currentUnitNamedSkinOperands
	legacy   *nap.CurrentShaderGlobalObservation
}

func (r currentUnitMechGlobalReceiver) ApplyGlobalVector(index int) error {
	return r.operands.ApplyObservedGlobalVector(r.CurrentShaderTechnique, index, r.legacy)
}

func (w *Window) publishCurrentUnitMechSuffix(report *UnitFigureReport, operands currentUnitNamedSkinOperands, legacy *nap.CurrentShaderGlobalObservation, shape *nap.RestShape, part *spatialPart) error {
	program := part.currentProgram
	if err := program.check(); err != nil {
		return err
	}
	if program.rawSkin == nil || !program.rawSkin.mech {
		return errors.New("Mech suffix lost its selected program")
	}
	technique := program.rawSkin.selection.Technique
	effect, _ := technique.Compiled()
	_, pixel, err := technique.PassPrograms(0)
	if err != nil {
		return err
	}
	team, err := currentFlagGlossParameterRange(effect, pixel, 13, "f3TeamColor", "GLOBAL", 0, 1, true)
	if err != nil {
		return err
	}
	receiver := currentUnitMechGlobalReceiver{CurrentShaderTechnique: technique, operands: operands, legacy: legacy}
	s := scene{w: w}
	started := w.assetStart()
	err = bindCurrentUnitGlobalVector(receiver, 13, &team, 0, &w.unitSkinParameters.fx, func(words []uint32) error {
		nativeStarted := w.assetStart()
		s.set(part.material, "set_shader_parameter", "unit_team_color", vec3{math.Float32frombits(words[0]), math.Float32frombits(words[1]), math.Float32frombits(words[2])})
		w.unitDrawWork.NativeSubmit.record(nativeStarted, len(words)*4, s.err != nil)
		return s.err
	})
	w.unitDrawWork.EffectBindInclusive.record(started, 0, err != nil)
	if err != nil {
		return err
	}
	fade, err := currentUnitMechFadeRange(effect, pixel)
	if err != nil {
		return err
	}
	started = w.assetStart()
	err = bindCurrentUnitMechFade(technique, shape.Material, &fade, &w.unitSkinParameters.fx, func(words []uint32) error {
		nativeStarted := w.assetStart()
		alpha := math.Float32frombits(words[3])
		s.set(part.material, "set_shader_parameter", "opacity", float64(alpha))
		w.unitDrawWork.NativeSubmit.record(nativeStarted, 4, s.err != nil)
		if s.err == nil {
			part.alpha = alpha
		}
		return s.err
	})
	w.unitDrawWork.EffectBindInclusive.record(started, 0, err != nil)
	if err != nil {
		return err
	}
	err = bindCurrentUnitMechTextures(program.rawSkin.gloss, shape.Alpha,
		func(parameter, slot int) error {
			return program.pool.setShapeTexture(report, technique, parameter, shape, slot, false)
		},
		func(function int, reference float64) error {

			s.set(part.material, "set_shader_parameter", "unit_alpha_func", function)
			s.set(part.material, "set_shader_parameter", "unit_alpha_ref", reference)
			return s.err
		},
		func(parameter int) error {
			texture, err := program.pool.currentUnitMechTextureValue(technique, parameter)
			if err != nil {
				return err
			}
			if texture, err = w.sampledTexture(texture); err != nil {
				return err
			}
			if parameter != 16 {
				err := program.bindCurrentUnitAuxiliarySampler(part, parameter, texture)

				program = part.currentProgram
				return err
			}
			return bindSpatialMaterialTexture(part, part.material, "albedo_tex", "albedo", texture)
		})
	if err != nil {
		return err
	}

	part.currentLight.completeLight()
	return nil
}

func (p *GeometryResidency) setShapeTexture(report *UnitFigureReport, technique *nap.CurrentShaderTechnique, parameter int, shape *nap.RestShape, slot int, shaderMap bool) error {
	if err := p.CheckShaderTextureAccess(technique); err != nil {
		return err
	}
	read := currentUnitMechTextureSource
	if shaderMap {
		read = currentUnitShaderSource
	}
	source, err := read(shape, slot)
	if err != nil {
		return err
	}
	if source == nil {

		if report != nil {
			report.ShaderDescriptorResults = append(report.ShaderDescriptorResults, ShaderDescriptorResult{Shape: shape.Object, Parameter: parameter, Result: currentTextureMissing})
		}
		return nil
	}
	value, err := p.currentSourceTextureLease(source)
	if err != nil {
		return err
	}
	return technique.SetTexture(p, parameter, value)
}

func (p *GeometryResidency) currentUnitMechTextureValue(technique *nap.CurrentShaderTechnique, parameter int) (cachedTexture, error) {
	value, err := technique.TextureParameterValue(p, parameter)
	if err != nil {
		return cachedTexture{}, err
	}
	if value == nil {
		return cachedTexture{}, nil
	}
	resident, ok := value.(*residentSourceTexture)
	if !ok || resident == nil || resident.pool != p {
		return cachedTexture{}, errors.New("Mech effect texture lost its actual renderer object")
	}
	return currentResidentSourceTextureValue(resident)
}
