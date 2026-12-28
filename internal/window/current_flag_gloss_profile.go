//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/fxscan"
)

var currentFlagGlossMaps = [...]int{6, 2, 7, 0, 4, 3}
var currentFlagGlossSamplers = [...]string{"flag_front", "flag_icon", "flag_back", "albedo_tex", "flag_environment", "flag_gloss"}

func currentFlagStagePair(vs, ps *fxscan.FXPayload) (bool, error) {
	if vs == nil || ps == nil || vs.Shader == nil || ps.Shader == nil {
		return false, unboundCurrentFlag("has no translation for the selected actual VS/PS")
	}
	switch {
	case vs.SHA256 == "2e9df42d21efcbbefbdbd99e0570292fee2556e43719fcf077a368131ec7ce61" &&
		ps.SHA256 == "613a3c01a47a54745074b19af54b3781e3567a34ff11c0de06b6f0ceda8a2afa":
		return false, nil
	case vs.SHA256 == "a9bc3e6c7c15957725a0c5894ffed8505544abb5d64471a6784471a19e81b8f4" &&
		ps.SHA256 == "f2d1e48136d062a52abeec4d9ce4ebdec8cefb1596b8bc893e5fa32ce004237c":
		return true, nil
	default:
		return false, unboundCurrentFlag("has no translation for the selected actual VS/PS")
	}
}

func currentFlagGlossSamplerProfile(effect *fxscan.CompiledEffect, technique, pass int, pixel *fxscan.FXPayload) error {
	return currentUnitSamplerProfiles(effect, technique, pass, pixel, []currentSamplerBinding{
		{"decal", 0, 1}, {"detail", -1, 3}, {"decal", 1, 3},
		{"base", -1, 1}, {"glow", 0, 1}, {"gloss", 0, 1},
	})
}

func currentFlagGlossParameterRange(effect *fxscan.CompiledEffect, vs *fxscan.FXPayload,
	parameter int, name, semantic string, first, count uint16, vector bool) (fxscan.D3D9ConstantTable, error) {
	var result fxscan.D3D9ConstantTable
	if effect == nil || vs == nil || vs.Shader == nil || parameter < 0 || parameter >= len(effect.Parameters) {
		return result, errors.New("Flag Gloss parameter lost its actual effect/VS")
	}
	binding := effect.Parameters[parameter]
	if binding.Name != name || len(binding.Annotations) != 0 || binding.TypeID < 0 || binding.TypeID >= len(effect.Types) {
		return result, unboundCurrentFlag("Gloss parameter differs from its authored descriptor")
	}
	declared := effect.Types[binding.TypeID]
	class, rows, columns := uint32(2), uint32(4), uint32(4)
	compiledClass := uint16(3)
	if vector {
		class, rows, columns, compiledClass = 1, 1, 3, 1
	}
	if declared.Name != name || declared.Semantic != semantic || declared.Class != class || declared.Type != 3 ||
		declared.Rows != rows || declared.Columns != columns || declared.Elements != 0 {
		return result, unboundCurrentFlag("Gloss parameter requires its exact nonarray matrixRows4x4 or GLOBAL float3")
	}
	found := false
	for _, table := range vs.Shader.ConstantTables {
		for index, constant := range table.Constants {
			if constant.RegisterSet != 2 || constant.RegisterIndex != first {
				continue
			}
			if found || constant.Name != name || constant.RegisterCount != count ||
				len(constant.EffectParameters) != 1 || constant.EffectParameters[0] != parameter ||
				constant.TypeID < 0 || constant.TypeID >= len(table.Types) {
				return result, unboundCurrentFlag("Gloss parameter has an ambiguous or changed CTAB span")
			}
			compiled := table.Types[constant.TypeID]
			if compiled.Class != compiledClass || compiled.Type != 3 || compiled.Rows != uint16(rows) ||
				compiled.Columns != uint16(columns) || compiled.Elements != 1 {
				return result, unboundCurrentFlag("Gloss parameter lost its matrixColumns/vector CTAB type")
			}
			result = table
			result.Constants = table.Constants[index : index+1 : index+1]
			found = true
		}
	}
	if !found {
		return result, unboundCurrentFlag(fmt.Sprintf("Gloss parameter%d has no actual CTAB prefix", parameter))
	}
	return result, nil
}

func (profile *currentFlagProgram) readGlossParameters(effect *fxscan.CompiledEffect, vs *fxscan.FXPayload) error {

	if _, err := currentFlagGlossParameterRange(effect, vs, 0, "mtxWorldViewProj", "WORLDVIEWPROJECTION", 0, 4, false); err != nil {
		return err
	}
	var err error
	profile.worldViewParameter, profile.worldParameter = 1, 2
	profile.worldViewTable, err = currentFlagGlossParameterRange(effect, vs, 1, "mtxWorldView", "WORLDVIEW", 7, 2, false)
	if err != nil {
		return err
	}
	profile.worldTable, err = currentFlagGlossParameterRange(effect, vs, 2, "mtxWorld", "WORLD", 4, 3, false)
	if err != nil {
		return err
	}
	for index, name := range [...]string{"f3UnitLightDir", "f3UnitLightDiffuse", "f3UnitAmbientColor"} {
		profile.lightParameters[index] = 7 + index
		profile.lightTables[index], err = currentFlagGlossParameterRange(effect, vs, 7+index, name, "GLOBAL", uint16(9+index), 1, true)
		if err != nil {
			return err
		}
	}
	return nil
}

func (p *currentFlagProgram) bindings() ([]int, []string) {
	if p.gloss {
		return currentFlagGlossMaps[:], currentFlagGlossSamplers[:]
	}
	return currentFlagMaps[:], currentFlagSamplers[:]
}

func (p *currentFlagProgram) shader(raster, mode, blend string) string {
	if p.gloss {
		return currentFlagGlossShader(raster, mode, blend)
	}
	return currentFlagShader(raster, mode, blend)
}

func currentFlagGlossShader(raster, mode, blend string) string {
	modes := "unshaded,fog_disabled"
	if raster != "" {
		modes += "," + raster
	}
	if mode != "" {
		modes += "," + mode
	}
	return "shader_type spatial;render_mode " + modes + ";" + spatialDisplayRGB +
		"uniform sampler2D flag_front:filter_linear_mipmap,repeat_enable;" +
		"uniform sampler2D flag_icon:filter_linear_mipmap,repeat_disable;" +
		"uniform sampler2D flag_back:filter_linear_mipmap,repeat_disable;" +
		"uniform sampler2D albedo_tex:filter_linear_mipmap,repeat_enable;" +
		"uniform sampler2D flag_environment:filter_linear_mipmap,repeat_enable;" +
		"uniform sampler2D flag_gloss:filter_linear_mipmap,repeat_enable;" +
		"uniform vec4 flag_world_x;uniform vec4 flag_world_y;uniform vec4 flag_world_z;" +
		"uniform vec4 flag_worldview_x;uniform vec4 flag_worldview_y;" +
		"uniform vec3 unit_light_direction;uniform vec3 unit_light_diffuse;uniform vec3 unit_light_ambient;" +
		"uniform int flag_alpha_func=0;uniform float flag_alpha_ref=0.;" +
		"varying vec4 flag_lighting;varying vec2 flag_environment_uv;" +
		"void vertex(){vec3 n=CUSTOM0.xyz;" +
		"vec3 wn=vec3(dot(n,flag_world_x.xyz),dot(n,flag_world_y.xyz),dot(n,flag_world_z.xyz));" +
		"wn=wn*inversesqrt(dot(wn,wn));float ndl=clamp(dot(wn,-unit_light_direction),0.,1.);" +
		"flag_lighting=vec4(clamp(ndl*unit_light_diffuse+unit_light_ambient,vec3(0.),vec3(1.)),1.);" +
		"flag_environment_uv=vec2(dot(n,flag_worldview_x.xyz)*0.5+0.5,dot(n,flag_worldview_y.xyz)*(-0.5)+0.5);}" +
		"void fragment(){vec3 front=texture(flag_front,UV).rgb;vec4 icon=texture(flag_icon,UV);" +
		"vec3 back=texture(flag_back,UV).rgb;vec4 base=texture(albedo_tex,UV);" +
		"vec4 environment=texture(flag_environment,flag_environment_uv);vec4 gloss=texture(flag_gloss,UV);" +
		"base.rgb=base.rgb*mix(front*icon.rgb,back,icon.a);" +
		"vec4 result=base*(environment*gloss+flag_lighting);float alpha=clamp(result.a,0.,1.);" +
		"if(flag_alpha_func==7 || (flag_alpha_func==1 && !(alpha<flag_alpha_ref)) || (flag_alpha_func==2 && !(alpha==flag_alpha_ref)) || (flag_alpha_func==3 && !(alpha<=flag_alpha_ref)) || (flag_alpha_func==4 && !(alpha>flag_alpha_ref)) || (flag_alpha_func==5 && !(alpha!=flag_alpha_ref)) || (flag_alpha_func==6 && !(alpha>=flag_alpha_ref)))discard;" +
		"ALBEDO=result.rgb;" + currentFlagDisplay(mode) + blend + "}"
}
