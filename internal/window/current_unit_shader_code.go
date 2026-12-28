//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "fmt"

func unitProgramShader(team bool, raw *currentUnitRawSkinProgram, raster, mode, blend string) string {
	return skinMaterialShader(team, raw, raster, mode, blend, false)
}

func skinMaterialShader(team bool, raw *currentUnitRawSkinProgram, raster, mode, blend string, scenePose bool) string {
	rgb, alpha := "base.rgb", "base.a*clamp(opacity,-1.,1.)"
	if team {
		rgb = "mix(unit_team_color,base.rgb,base.a)"
		alpha = "clamp(opacity,-1.,1.)"
	}

	display := "ALBEDO=display_rgb(ALBEDO);"
	if spatialConvertsOutput(mode) {
		display = ""
	}
	declarations, vertex, normal := "", "", "normalize(CUSTOM0.xyz)"
	fragmentPrefix, textureSuffix := "", ""
	if raw != nil {
		if scenePose {
			declarations, vertex = raw.sceneSkinVertex()
		} else {
			declarations, vertex = raw.shaderVertex()
		}
		normal = "unit_skin_normal"
		if raw.fog && !scenePose {

			declarations += "uniform sampler2D unit_fow:filter_linear_mipmap,repeat_disable;"
			textureSuffix = "ALBEDO=texture(unit_fow,unit_fow_uv).rgb*ALBEDO;"
		}
		if raw.gloss {

			declarations += "uniform sampler2D unit_gloss:filter_linear_mipmap,repeat_enable;uniform sampler2D unit_environment:filter_linear_mipmap,repeat_enable;"
			textureSuffix = "vec3 unit_gloss_rgb=texture(unit_gloss,UV).rgb;vec3 unit_environment_rgb=texture(unit_environment,vec2(unit_gloss_uv.x,-unit_gloss_uv.y)).rgb;ALBEDO=ALBEDO+unit_environment_rgb*unit_gloss_rgb;"
			if !raw.mech {
				declarations += "uniform bool unit_gloss_active;"
				textureSuffix = "if(unit_gloss_active){" + textureSuffix + "}"
			}
		}
		if raw.mech {

			declarations += "uniform sampler2D unit_decal:filter_linear_mipmap,repeat_enable;"
			fragmentPrefix = "vec4 unit_decal_sample=texture(unit_decal,unit_decal_uv);"
			rgb = "mix(" + rgb + ",unit_decal_sample.rgb,unit_decal_sample.a)"
		}
	}
	if scenePose {
		declarations += mapSpatialFogDeclaration
		vertex += "fog_uv=projected_map_fog(unit_world);"

		textureSuffix += "vec3 fog=" + projectedFogSample + ";if(all(lessThanEqual(fog,vec3(0.))))discard;"
		if raw.fog {
			textureSuffix += "ALBEDO*=fog;"
		}
	}
	modes := "unshaded,fog_disabled"
	if raster != "" {
		modes += "," + raster
	}
	if mode != "" {
		modes += "," + mode
	}
	code := fmt.Sprintf("shader_type spatial;render_mode %s;"+
		"uniform sampler2D albedo_tex:filter_linear_mipmap,repeat_enable;uniform float opacity=1.;"+
		"uniform vec3 unit_team_color;uniform vec3 unit_light_direction;uniform vec3 unit_light_diffuse;uniform vec3 unit_light_ambient;"+
		"uniform int unit_alpha_func=0;uniform float unit_alpha_ref=0.;varying vec3 unit_lighting;%s%s"+
		"void vertex(){%s vec3 normal=%s;float ndl=clamp(dot(normal,-unit_light_direction),0.,1.);unit_lighting=clamp(ndl*unit_light_diffuse+unit_light_ambient,vec3(0.),vec3(1.));}"+
		"void fragment(){vec4 base=texture(albedo_tex,UV);%sfloat alpha=%s;"+
		"if(unit_alpha_func==7 || (unit_alpha_func==1 && !(alpha<unit_alpha_ref)) || (unit_alpha_func==2 && !(alpha==unit_alpha_ref)) || (unit_alpha_func==3 && !(alpha<=unit_alpha_ref)) || (unit_alpha_func==4 && !(alpha>unit_alpha_ref)) || (unit_alpha_func==5 && !(alpha!=unit_alpha_ref)) || (unit_alpha_func==6 && !(alpha>=unit_alpha_ref)))discard;"+
		"ALBEDO=%s*unit_lighting;%s%s%s}", modes, spatialDisplayRGB, declarations, vertex, normal, fragmentPrefix, alpha, rgb, textureSuffix, display, blend)
	return code
}
