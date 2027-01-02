//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "unit_mesh.h"
*/
import "C"

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

const currentUnitColorVariant int32 = 0
const currentUnitStageSpecialization uint64 = 1<<0 | 1<<1 | 1<<2 | 1<<3 | 1<<4 | 1<<5 | 1<<6 | 1<<21

func (p *GeometryResidency) checkShaderTechniqueOwner(t *nap.CurrentShaderTechnique) error {
	if err := p.check(); err != nil {
		return err
	}
	if t == nil {
		return errors.New("shader factory has no reached technique")
	}
	if p.w.textures.catalog == nil {
		return errors.New("shader factory has no active effect catalog")
	}
	library, err := p.w.textures.catalog.EffectLibrarySHA()
	if err != nil {
		return err
	}
	if library != t.Source().LibrarySHA256 {
		return errors.New("shader technique belongs to another actual FX library")
	}
	return nil
}

func (p *GeometryResidency) ShaderParameterUsed(t *nap.CurrentShaderTechnique, index int) (bool, error) {
	if err := p.checkShaderTechniqueOwner(t); err != nil {
		return false, err
	}
	return t.SourceParameterUsed(index)
}

func (p *GeometryResidency) ShaderGlobal(request nap.CurrentShaderGlobalRequest) (bool, error) {
	if err := p.check(); err != nil {
		return false, err
	}
	return request.Apply()
}

func (p *GeometryResidency) ResetShaderTextureStages() error {
	if err := p.check(); err != nil {
		return err
	}
	return p.w.RequireVertexExecution(VertexProgrammableOnly)
}

func (p *GeometryResidency) findUnitFactoryProgram(t *nap.CurrentShaderTechnique) *currentUnitProgram {
	for _, program := range p.unitPrograms {
		if program.factoryTechnique == t {
			return program
		}
	}
	return nil
}

const currentForwardColorVariant int32 = 18

func currentShaderValidationKey(actual RendererIdentity) (ProgramCompileKey, error) {
	switch {
	case actual.Backend == RendererCompatibility && actual.Method == "gl_compatibility" && actual.Driver == "opengl3":
		return ProgramCompileKey{ProgramCompilerGLES3, currentUnitColorVariant, currentUnitStageSpecialization}, nil
	case actual.Backend == RendererForwardPlus && actual.Method == "forward_plus" && actual.Driver == "vulkan":
		return ProgramCompileKey{ProgramCompilerForwardClustered, currentForwardColorVariant, 0}, nil
	default:
		return ProgramCompileKey{}, &nap.UnsupportedCurrent{Operation: "shader factory has no compiler key for the actual renderer"}
	}
}

func currentShaderTechniqueCompilation(key ProgramCompileKey, result ProgramCompilation) (bool, error) {
	var expected ProgramCompilation
	switch {
	case key == (ProgramCompileKey{ProgramCompilerGLES3, currentUnitColorVariant, currentUnitStageSpecialization}):
		expected = ProgramLinked
	case key == (ProgramCompileKey{ProgramCompilerForwardClustered, currentForwardColorVariant, 0}):
		expected = ProgramDeviceShaderReady
	default:
		return false, &nap.UnsupportedCurrent{Operation: "shader factory received an unsupported exact compiler key"}
	}
	if result == expected {
		return true, nil
	}
	if result == ProgramRejected && key.Family == ProgramCompilerGLES3 {
		return false, nil
	}
	if result == ProgramUnavailable {
		return false, &nap.UnsupportedCurrent{Operation: "shader factory needs an actual exact-key compilation observation"}
	}
	return false, &nap.UnsupportedCurrent{Operation: fmt.Sprintf("shader factory result %d does not prove compiler family %d", result, key.Family)}
}

func (p *currentUnitProgram) observeShaderTechnique() (bool, error) {
	if err := p.check(); err != nil {
		return false, err
	}
	actual, err := p.pool.w.RendererIdentity()
	if err != nil {
		return false, err
	}
	key, err := currentShaderValidationKey(actual)
	if err != nil {
		return false, err
	}
	result, err := p.ObserveVariant(key)
	if err != nil {
		return false, err
	}
	return currentShaderTechniqueCompilation(key, result)
}

func (p *GeometryResidency) ValidateShaderTechnique(t *nap.CurrentShaderTechnique) (bool, error) {
	if err := p.checkShaderTechniqueOwner(t); err != nil {
		return false, err
	}
	program := p.findUnitFactoryProgram(t)
	if program == nil {
		var fx *currentFXProgram
		var code string
		if t.Source().EffectSHA256 == currentFlagEffectSHA {
			profile, err := currentFlagTechniqueProfile(t)
			if err != nil {
				return false, err
			}
			code = profile.shader("", "", "ALPHA=alpha;")
		} else if t.Source().EffectSHA256 == currentSymbolEffectSHA {
			if _, err := currentSymbolTechniqueProfile(t); err != nil {
				return false, err
			}
			code = currentSymbolShader("cull_disabled,depth_test_disabled,depth_draw_never")
		} else if isCurrentMechNonShader(t) {
			if _, err := currentMechNonShaderTechnique(t); err != nil {
				return false, err
			}
			code = currentMechNonShaderShader("cull_disabled,depth_test_disabled,depth_draw_never", "blend_mix", "ALPHA=alpha;")
		} else {
			stages, err := currentUnitRawSkinTechnique(t)
			if err == nil {
				code = unitProgramShader(stages.team, stages, "", "", "ALPHA=alpha;")
			} else {
				if family, _, _, _ := nap.RecognizeCurrentSkinStages(t); family != nap.CurrentSkinStageUnknown {
					return false, err
				}
				fx, err = compileCurrentFX(t)
				if err != nil {
					return false, err
				}
				code = fx.shader("cull_disabled,depth_test_disabled,depth_draw_never", "blend_mix", "ALPHA=alpha;")
			}
		}

		program = &currentUnitProgram{pool: p, factoryTechnique: t, code: code, fx: fx}
		if err := program.retainNative(); err != nil {
			return false, err
		}
	}
	return program.observeShaderTechnique()
}

func (p *GeometryResidency) SetShaderStateManager(t *nap.CurrentShaderTechnique) error {
	if err := p.check(); err != nil {
		return err
	}
	if t == nil {
		return errors.New("shader state manager has no reached technique")
	}
	program := p.findUnitFactoryProgram(t)
	if program == nil {
		return &nap.UnsupportedCurrent{Operation: "shader state manager requires its reached factory program lease"}
	}
	if err := program.check(); err != nil {
		return err
	}
	var failure C.x5_win_error
	if C.x5_unit_program_set_state_manager(program.native, p.w.native, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	return nil
}

func (p *currentUnitProgram) prepareRawBind() error {
	if err := p.check(); err != nil {
		return err
	}
	if p.rawSkin == nil || p.rawSkin.selection.Technique == nil {
		return errors.New("raw bind has no actual selected technique")
	}
	return p.prepareSelectedBind(p.rawSkin.selection.Technique)
}

func (p *currentUnitProgram) prepareSelectedBind(technique *nap.CurrentShaderTechnique) error {
	if err := p.check(); err != nil {
		return err
	}
	if technique == nil {
		return errors.New("selected bind has no actual technique")
	}
	factory := p.pool.findUnitFactoryProgram(technique)
	if factory == nil {
		return &nap.UnsupportedCurrent{Operation: "raw bind has no retained factory state-manager owner"}
	}
	if err := factory.check(); err != nil {
		return err
	}
	upload := p.pool.w.borrowSceneCall("", 0)
	defer p.pool.w.releaseSceneCall(upload)
	if C.x5_unit_program_inherit_state_manager(p.native, factory.native, &upload.failure) == 0 {
		return errors.New(C.GoString(&upload.failure.text[0]))
	}
	ok, err := p.observeShaderTechnique()
	if err != nil {
		return err
	}
	if !ok {
		return &nap.UnsupportedCurrent{Operation: "actual inherited Unit material program was rejected by the driver"}
	}
	return nil
}

var _ nap.CurrentShaderFactoryBackend = (*GeometryResidency)(nil)
