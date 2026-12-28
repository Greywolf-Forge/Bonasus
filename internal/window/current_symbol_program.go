//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
)

func currentSymbolRaster(stencil *nap.NIFStencilPropertyRaw) (string, error) {

	return spatialBodyRasterValues(&nap.NIFZBufferPropertyRaw{Flags: 0, TestFunction: 3}, stencil, false)
}

func (p *GeometryResidency) selectCurrentSymbolProgram(source, shader string, profile *currentSymbolProgram, raster string) (*currentUnitProgram, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, unboundCurrentSymbol("missing selected profile")
	}
	if err := p.checkShaderTechniqueOwner(profile.selection.Technique); err != nil {
		return nil, err
	}
	for _, retained := range p.unitPrograms {
		if retained.materialBase == nil && retained.symbol != nil && retained.symbol.selection == profile.selection &&
			retained.symbol.raster == raster && retained.source == source && retained.shader == shader {
			if err := retained.check(); err != nil {
				return nil, err
			}
			return retained, nil
		}
	}
	profile.raster = raster
	program := &currentUnitProgram{pool: p, source: source, shader: shader, symbol: profile, code: currentSymbolShader(raster)}
	if err := program.retainNative(); err != nil {
		return nil, err
	}
	return program, nil
}

func (p *GeometryResidency) applyCurrentSymbolShader(item nap.CurrentDrawObject, execution nap.CurrentGeometryTextureExecution, selection nap.CurrentShaderSelection) error {
	profile, err := currentSymbolSelection(selection)
	if err != nil {
		return err
	}
	if err := p.checkShaderTechniqueOwner(selection.Technique); err != nil {
		return err
	}

	if _, err := execution.ConstructCurrentSourceType1(currentSourceType1Renderer{pool: p}, p.CurrentSkinCapabilities); err != nil {
		return err
	}
	s := scene{w: p.w}
	if err := p.w.writeCurrentFogPropertyOffWith(execution.FogProperty, func(part *spatialPart, name string, value bool) error {
		part.currentParameter(&s, name, value)
		return s.err
	}); err != nil {
		return err
	}
	shader, _, err := execution.ShaderName()
	if err != nil {
		return err
	}
	values, err := execution.Raster()
	if err != nil {
		return err
	}
	var stencil *nap.NIFStencilPropertyRaw
	if values.StencilPresent {
		stencil = &values.Stencil
	}
	raster, err := currentSymbolRaster(stencil)
	if err != nil {
		return err
	}
	program, err := p.selectCurrentSymbolProgram(item.Source, shader, profile, raster)
	if err != nil {
		return err
	}
	if err := program.check(); err != nil {
		return err
	}
	for sampler := uint32(0); sampler < 4; sampler++ {
		if err := p.w.requireCurrentSamplerSRGB(sampler, 0); err != nil {
			return err
		}
	}
	return applyCurrentSymbolShaderPrefix(selection.Technique, execution.CaptureParameter)
}

func (p *currentUnitProgram) validateSymbol(source string, shape *nap.RestShape) error {
	if p.symbol == nil || shape == nil || source != p.source {
		return errors.New("SymbolShader changed its retained physical source/program")
	}
	selection, selected := shape.CurrentShaderSelection()
	if !selected || selection != p.symbol.selection {
		return unboundCurrentSymbol("changed its selected BC before retirement")
	}
	raster, err := currentSymbolRaster(shape.Raster.Stencil)
	if err != nil {
		return err
	}
	if raster != p.symbol.raster {
		return unboundCurrentSymbol("changed inherited raster beyond the retained Shader lease")
	}
	return nil
}
