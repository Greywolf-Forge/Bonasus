//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
)

func currentMechNonShaderShader(raster, mode, blend string) string {
	return "shader_type spatial;render_mode unshaded,fog_disabled," + raster + "," + mode + ";" + spatialDisplayRGB +
		"uniform sampler2D mech_detail:filter_linear_mipmap,repeat_enable;" +
		"uniform sampler2D mech_decal:filter_linear_mipmap,repeat_enable;" +
		"uniform vec4 mech_decal_x;uniform vec4 mech_decal_y;uniform vec4 mech_factor;" +
		"uniform int unit_alpha_func;uniform float unit_alpha_ref;varying vec2 mech_uv;" +
		"void vertex(){vec4 uv=vec4(UV,0.,1.);mech_uv=vec2(dot(uv,mech_decal_x),dot(uv,mech_decal_y));}" +
		"void fragment(){vec4 detail=texture(mech_detail,UV);vec4 decal=texture(mech_decal,mech_uv);" +
		"vec3 current=mix(mech_factor.rgb,detail.rgb,detail.a);float alpha=mech_factor.a;" +
		"if(unit_alpha_func==7||(unit_alpha_func==1&&!(alpha<unit_alpha_ref))||" +
		"(unit_alpha_func==2&&!(alpha==unit_alpha_ref))||(unit_alpha_func==3&&!(alpha<=unit_alpha_ref))||" +
		"(unit_alpha_func==4&&!(alpha>unit_alpha_ref))||(unit_alpha_func==5&&!(alpha!=unit_alpha_ref))||" +
		"(unit_alpha_func==6&&!(alpha>=unit_alpha_ref)))discard;" +
		"ALBEDO=mix(current,decal.rgb,decal.a);" + currentMechNonShaderDisplay(mode) + blend + "}"
}

func currentMechNonShaderDisplay(mode string) string {
	if spatialConvertsOutput(mode) {
		return ""
	}
	return "ALBEDO=display_rgb(ALBEDO);"
}

func currentMechNonShaderCode(depth *nap.NIFZBufferPropertyRaw, stencil *nap.NIFStencilPropertyRaw, alpha *nap.NIFAlphaPropertyRaw) (string, error) {
	raster, err := spatialBodyRasterValues(depth, stencil, false)
	if err != nil {
		return "", err
	}
	mode, blend, err := spatialBlend(alpha)
	if err != nil {
		return "", err
	}
	code := currentMechNonShaderShader(raster, mode, blend)
	code, _ = worldMaterialOrderValues(code, alpha, depth, 22)
	return code, nil
}

func (p *GeometryResidency) applyCurrentMechNonShader(item nap.CurrentDrawObject, execution nap.CurrentGeometryTextureExecution, selection nap.CurrentShaderSelection, capture func(int) error) error {
	profile, err := currentMechNonShaderSelection(selection)
	if err != nil {
		return err
	}
	if err := p.checkShaderTechniqueOwner(selection.Technique); err != nil {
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
	raster, err := execution.Raster()
	if err != nil {
		return err
	}
	var depth *nap.NIFZBufferPropertyRaw
	var stencil *nap.NIFStencilPropertyRaw
	if raster.DepthPresent {
		depth = &nap.NIFZBufferPropertyRaw{Flags: raster.DepthFlags, TestFunction: raster.DepthTestFunction}
	}
	if raster.StencilPresent {
		stencil = &raster.Stencil
	}
	value, present, err := execution.Alpha()
	if err != nil {
		return err
	}
	var alpha *nap.NIFAlphaPropertyRaw
	if present {
		alpha = &value
	}
	if err := p.retainCurrentMechNonShader(item.Source, shader, profile, depth, stencil, alpha); err != nil {
		return err
	}
	return applyCurrentMechNonShaderPrefix(selection.Technique, capture, execution.GetDecalTextureMatrix)
}

func (p *GeometryResidency) retainCurrentMechNonShader(source, shader string, profile *currentMechNonShaderProgram, depth *nap.NIFZBufferPropertyRaw, stencil *nap.NIFStencilPropertyRaw, alpha *nap.NIFAlphaPropertyRaw) error {
	selection := profile.selection
	code, err := currentMechNonShaderCode(depth, stencil, alpha)
	if err != nil {
		return err
	}
	profile.code = code
	var program *currentUnitProgram
	for _, retained := range p.unitPrograms {
		if retained.materialBase == nil && retained.mechFixed != nil && retained.mechFixed.selection == selection &&
			retained.source == source && retained.shader == shader && retained.mechFixed.code == code {
			program = retained
			break
		}
	}
	if program == nil {
		program = &currentUnitProgram{pool: p, source: source, shader: shader, mechFixed: profile, code: code}
		if err := program.retainNative(); err != nil {
			return err
		}
	}
	if err := program.check(); err != nil {
		return err
	}
	return requireCurrentUnitMechSamplerSRGB(false, p.w.requireCurrentSamplerSRGB)
}

func (p *currentUnitProgram) validateMechNonShader(source string, shape *nap.RestShape) error {
	if p.mechFixed == nil || shape == nil || source != p.source || shape.Shader != p.shader {
		return errors.New("MechNonShader changed its retained source/program")
	}
	selection, selected := shape.CurrentShaderSelection()
	if !selected || selection != p.mechFixed.selection {
		return unboundCurrentMechNonShader("changed its captured selected BC")
	}

	if shape.Specular != nil && shape.Specular.Flags&1 != 0 {
		return unboundCurrentMechNonShader("secondary specular is not qualified")
	}
	code, err := currentMechNonShaderCode(shape.Raster.Depth, shape.Raster.Stencil, shape.Alpha)
	if err != nil {
		return err
	}
	if code != p.mechFixed.code {
		return unboundCurrentMechNonShader("changed inherited raster/alpha beyond its reached ShaderDraw")
	}
	return nil
}

func (w *Window) selectCurrentMechNonShaderDrawProgram(source string, shape *nap.RestShape, previous *currentUnitProgram) (*currentUnitProgram, error) {
	if w == nil || shape == nil {
		return nil, errors.New("MechNonShader lacks its current Window/Geometry")
	}
	selection, selected := shape.CurrentShaderSelection()
	if !selected {
		return nil, unboundCurrentMechNonShader("requires actual factory/library selection")
	}
	if _, err := currentMechNonShaderSelection(selection); err != nil {
		return nil, err
	}
	pool, err := w.SharedGeometryResidency()
	if err != nil {
		return nil, err
	}
	if err := pool.checkShaderTechniqueOwner(selection.Technique); err != nil {
		return nil, err
	}
	if previous != nil {
		if previous.pool != pool {
			return nil, errors.New("MechNonShader previous program belongs to another Window")
		}
		if err := previous.check(); err != nil {
			return nil, err
		}
		if err := previous.validateMechNonShader(source, shape); err != nil {
			return nil, err
		}
		return previous, nil
	}
	code, err := currentMechNonShaderCode(shape.Raster.Depth, shape.Raster.Stencil, shape.Alpha)
	if err != nil {
		return nil, err
	}
	for _, retained := range pool.unitPrograms {
		if retained.materialBase == nil && retained.mechFixed != nil && retained.mechFixed.selection == selection &&
			retained.source == source && retained.shader == shape.Shader && retained.mechFixed.code == code {
			if err := retained.check(); err != nil {
				return nil, err
			}
			if err := retained.validateMechNonShader(source, shape); err != nil {
				return nil, err
			}
			return retained, nil
		}
	}
	return nil, unboundCurrentMechNonShader("requires its reached ShaderDraw program before publication")
}
