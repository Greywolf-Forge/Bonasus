//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"slices"

	"bonasusx5/internal/nap"
)

type unitMechMaterial struct {
	source  nap.UnitMechNonShaderMaterial
	decal   cachedTexture
	mapping spatialUV
}

func unitMechNonShaderShader(sh *nap.RestShape, material nap.UnitMechNonShaderMaterial) (string, error) {
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return "", err
	}
	mode, blend, err := spatialBlend(sh.Alpha)
	if err != nil {
		return "", err
	}
	cut := ""
	if sh.Alpha != nil {
		cut = spatialAlphaCut(sh.Alpha)
	}

	uv, transform, err := spatialReaderUV(currentUVDescriptor(material.Decal), "unit_decal_tex", "unit_decal", "UV")
	if err != nil {
		return "", err
	}
	display := "ALBEDO=display_rgb(ALBEDO);"
	if spatialConvertsOutput(mode) {

		display = ""
	}
	return fmt.Sprintf(
		"shader_type spatial; render_mode unshaded,fog_disabled,%s,%s;"+
			"uniform sampler2D albedo_tex:filter_linear_mipmap,repeat_enable;"+
			"uniform sampler2D unit_decal_tex:filter_linear_mipmap,repeat_enable;"+
			"uniform vec4 unit_team_factor;%s%s"+
			"varying vec2 unit_decal_coordinates;"+
			"void vertex(){unit_decal_coordinates=%s;}"+
			"void fragment(){vec4 detail=texture(albedo_tex,UV);"+
			"vec4 decal=texture(unit_decal_tex,unit_decal_coordinates);"+
			"vec3 current=mix(unit_team_factor.rgb,detail.rgb,detail.a);"+
			"float alpha=unit_team_factor.a;%s"+
			"ALBEDO=mix(current,decal.rgb,decal.a);%s%s}",
		raster, mode, spatialDisplayRGB, transform, uv, cut, display, blend), nil
}

func projectUnitMechShape(sh *nap.RestShape, material nap.UnitMechNonShaderMaterial) nap.RestShape {
	view := *sh
	texturing := *sh.Texturing
	texturing.Textures = slices.Clone(sh.Texturing.Textures)
	texturing.Textures[2] = material.Detail
	view.Texturing = &texturing
	return view
}

func (l *Land) prepareUnitFigureMaterial(stream string, sh *nap.RestShape, part *spatialPart, src UnitFigure) (nap.RestShape, cachedTexture, string, int, []SceneTexture, error) {
	if sh.Shader != "TCiv4MechNonShader" {
		code, slot, err := unitShader(sh, src.Color)
		if err != nil {
			return nap.RestShape{}, cachedTexture{}, "", 0, nil, err
		}
		tex, err := l.window.loadModelTexture(stream, sh.TextureFiles[slot])
		return *sh, tex, code, slot, nil, err
	}
	material, err := nap.PrepareUnitMechNonShader(sh, src.PrimaryColor)
	if err != nil {
		return nap.RestShape{}, cachedTexture{}, "", 0, nil, err
	}
	code, err := unitMechNonShaderShader(sh, material)
	if err != nil {
		return nap.RestShape{}, cachedTexture{}, "", 0, nil, err
	}
	detail, err := l.window.loadModelTexture(stream, material.DetailFile)
	if err != nil {
		return nap.RestShape{}, cachedTexture{}, "", 0, nil, err
	}
	decal, err := l.window.loadModelTexture(stream, material.DecalFile)
	if err != nil {
		return nap.RestShape{}, cachedTexture{}, "", 0, nil, err
	}
	code = spatialMips(code, decal, 2, "unit_decal_tex", "unit_decal", "repeat_enable")
	part.unitMech = &unitMechMaterial{source: material, decal: decal}
	return projectUnitMechShape(sh, material), detail, code, 2, []SceneTexture{decal.info}, nil
}

func (l *Land) bindUnitMechMaterial(sh *nap.RestShape, part *spatialPart, color nap.UnitPrimaryColor) error {
	if part.unitMech == nil {
		return nil
	}
	if err := bindSpatialMaterialTexture(part, part.material, "unit_decal_tex", "unit_decal", part.unitMech.decal); err != nil {
		return err
	}
	s := scene{w: l.window}
	s.set(part.material, "set_shader_parameter", "unit_team_factor", vec4(part.unitMech.source.TextureFactor))
	if s.err != nil {
		return s.err
	}
	return l.updateUnitMechMaterial(&s, sh, part, color)
}

func (l *Land) updateUnitMechMaterial(s *scene, sh *nap.RestShape, part *spatialPart, color nap.UnitPrimaryColor) error {
	held := part.unitMech
	if held == nil {
		return nil
	}
	material, err := nap.PrepareUnitMechNonShader(sh, color)
	if err != nil {
		return err
	}
	if material.DetailFile != held.source.DetailFile || material.DecalFile != held.source.DecalFile ||
		material.Detail.SourceTexture != held.source.Detail.SourceTexture || material.Decal.SourceTexture != held.source.Decal.SourceTexture {
		return errors.New("Unit MechNonShader changed a physical texture binding")
	}
	if material.PackedColor != held.source.PackedColor {
		s.set(part.material, "set_shader_parameter", "unit_team_factor", vec4(material.TextureFactor))
		if s.err != nil {
			return s.err
		}
	}
	if err := updateSpatialReaderUV(s, part.material, &held.mapping, currentUVDescriptor(material.Decal), "unit_decal"); err != nil {
		return err
	}
	held.source = material
	return nil
}
