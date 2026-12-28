//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (p *GeometryResidency) ShaderDraw(request nap.CurrentShaderParameterRequest, camera nap.CurrentShaderDrawCamera) (*nap.CurrentShaderParameterResult, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	return request.Apply(func(role nap.CurrentShaderDrawRole) error {
		return visitCurrentShaderDrawRole(role, p.w.currentOrdinaryBaseSamplerInput, func(item nap.CurrentDrawObject, execution nap.CurrentGeometryTextureExecution, selection nap.CurrentShaderSelection) error {
			if selection.Technique.Source().EffectSHA256 == currentSymbolEffectSHA {
				return p.applyCurrentSymbolShader(item, execution, selection)
			}
			if isCurrentMechNonShader(selection.Technique) {
				return p.applyCurrentMechNonShader(item, execution, selection, execution.CaptureParameter)
			}
			_, err := p.prepareCurrentMechShader(item, execution, selection, camera, execution.CaptureParameter)
			return err
		})
	})
}

func (p *GeometryResidency) prepareCurrentMechShader(item nap.CurrentDrawObject, execution nap.CurrentGeometryTextureExecution,
	selection nap.CurrentShaderSelection, camera nap.CurrentShaderDrawCamera, capture func(int) error) (*currentUnitProgram, error) {
	profile, err := currentUnitMechRawSkinSelection(selection)
	if err != nil {
		return nil, err
	}

	if p.w.textures.catalog == nil {
		return nil, errors.New("raw Unit receiver has no active effect catalog")
	}
	library, err := p.w.textures.catalog.EffectLibrarySHA()
	if err != nil {
		return nil, err
	}
	if library != selection.Technique.Source().LibrarySHA256 {
		return nil, errors.New("raw Unit selection belongs to another actual FX library")
	}
	s := scene{w: p.w}
	if err := p.w.writeCurrentFogPropertyOffWith(execution.FogProperty, func(part *spatialPart, name string, value bool) error {
		part.currentParameter(&s, name, value)
		return s.err
	}); err != nil {
		return nil, err
	}
	shader, _, err := execution.ShaderName()
	if err != nil {
		return nil, err
	}

	program, err := p.selectCurrentUnitMechProgram(item.Source, shader, execution, profile)
	if err != nil {
		return nil, err
	}
	if err := program.check(); err != nil {
		return nil, err
	}

	if err := requireCurrentUnitMechSamplerSRGB(profile.gloss, p.w.requireCurrentSamplerSRGB); err != nil {
		return nil, err
	}
	err = applyCurrentMechShaderPrefix(profile.gloss, selection.Technique, capture,
		func() ([16]uint32, error) {

			state, err := p.currentShaderCameraState()
			if err != nil {
				return [16]uint32{}, err
			}
			return currentUnitViewProjection(camera, state)
		},
		func() ([16]uint32, error) {
			return currentUnitGlossInverseViewValues(camera.Eye, camera.Basis)
		}, execution.GetDecalTextureMatrix)
	return program, err
}

func visitCurrentShaderDrawRole(role nap.CurrentShaderDrawRole, sample func(uint32, uint32) (nap.CurrentOrdinaryBaseSamplerInput, error),
	visit func(nap.CurrentDrawObject, nap.CurrentGeometryTextureExecution, nap.CurrentShaderSelection) error) error {
	return role.VisitDrawObjects(func(item nap.CurrentDrawObject) error {
		if err := visitCurrentShaderDrawObject(role, item, visit); err != nil {
			return err
		}
		return role.PrepareOrdinaryBaseTexture(sample)
	})
}

func visitCurrentShaderDrawObject(role nap.CurrentShaderDrawRole, item nap.CurrentDrawObject, visit func(nap.CurrentDrawObject, nap.CurrentGeometryTextureExecution, nap.CurrentShaderSelection) error) error {
	if item.Particle || item.LegacyParticle {
		return nil
	}
	return role.WithGeometryTextureExecution(item.Object, func(execution nap.CurrentGeometryTextureExecution) error {
		selection, selected, err := execution.Selection()
		if err != nil || !selected {
			return err
		}
		if selection.Technique == nil {
			return errors.New("selected CURRENT shader has no actual technique")
		}
		switch selection.Technique.Source().EffectSHA256 {
		case currentUnitMechEffectSHA, currentSymbolEffectSHA:
		default:
			return nil
		}
		return visit(item, execution, selection)
	})
}

type currentMechShaderParameterReceiver interface {
	ApplyGlobalVector(int) error
	SetMatrix(int, [16]uint32) error
}

func applyCurrentMechShaderPrefix(gloss bool, receiver currentMechShaderParameterReceiver, capture func(int) error,
	viewProjection, inverseView func() ([16]uint32, error),
	getDecal func() (nap.NIFMatrix3Raw, bool, error)) error {
	for parameter := 6; parameter <= 8; parameter++ {
		if err := receiver.ApplyGlobalVector(parameter); err != nil {
			return err
		}
		if err := capture(parameter); err != nil {
			return err
		}
	}
	for index, read := range [...]func() ([16]uint32, error){viewProjection, inverseView} {
		if index == 1 && !gloss {
			continue
		}
		words, err := read()
		if err != nil {
			return err
		}
		parameter := 9 + index
		if err := receiver.SetMatrix(parameter, words); err != nil {
			return err
		}
		if err := capture(parameter); err != nil {
			return err
		}
	}
	matrix, present, err := getDecal()
	if err != nil {
		return err
	}
	var actual *nap.NIFMatrix3Raw
	if present {
		actual = &matrix
	}
	if err := receiver.SetMatrix(11, currentEffectTextureMatrix4(actual)); err != nil {
		return err
	}
	return capture(11)
}
