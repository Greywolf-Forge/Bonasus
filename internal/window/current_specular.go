//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"strings"
)

const currentSpecularUniforms = `
uniform bool current_specular_enabled=false;
uniform bool current_local_viewer;
uniform bool current_color_vertex;
uniform bool current_has_color0;
uniform int current_specular_source;
uniform vec3 current_specular;
uniform float current_power;
uniform vec3 current_light_specular;
varying vec3 current_secondary0;
vec3 current_highlight(vec3 n,vec3 view_dir,vec3 incoming,vec3 energy) {
    if(all(equal(energy,vec3(0.0))) || dot(n,incoming)<=0.0){return vec3(0.0);}
    vec3 halfway=view_dir+incoming;
    float half_length=length(halfway);
    if(half_length==0.0){return vec3(0.0);}
    float ndh=max(0.0,dot(n,halfway/half_length));
    return energy*pow(ndh,current_power);
}
`
const currentSecondaryInputs = `
    if(!current_specular_enabled){return vec3(0.0);}
    vec3 coefficient=current_specular;
    if(current_color_vertex && current_specular_source==1 && current_has_color0){coefficient=vertex_rgba.rgb;}
    if(all(equal(coefficient,vec3(0.0)))){return vec3(0.0);}
    vec3 n=current_normal(source_normal);
    vec3 eye=vec3(render_delta.x,-render_delta.z,render_delta.y);
    float eye_length=length(eye);
    if(eye_length==0.0){return vec3(0.0);}
    vec3 view_dir=eye/eye_length;
`
const currentSpecularLighting = currentSpecularUniforms + `vec3 current_secondary(vec3 source_normal, vec4 vertex_rgba, vec3 render_delta) {` + currentSecondaryInputs + `
    return clamp(coefficient*current_highlight(n,view_dir,current_light_direction,current_light_specular),vec3(0.0),vec3(1.0));
}
`

const (
	specularCascade         = "ALBEDO=fog*v.rgb*current_primary0.rgb;"
	specularPrimaryVertex   = "void vertex(){current_primary0=current_primary(CUSTOM0.xyz,CUSTOM3);"
	specularSecondaryVertex = "current_secondary0=current_secondary(CUSTOM0.xyz,CUSTOM3,current_local_viewer ? CAMERA_POSITION_WORLD-(MODEL_MATRIX*vec4(VERTEX,1.0)).xyz : INV_VIEW_MATRIX[2].xyz);"
	specularSecondary       = "if(current_specular_enabled){ALBEDO=clamp(ALBEDO+current_secondary0,vec3(0.0),vec3(1.0));}"
)

func currentOrdinarySpecularBaseOutput(code string) (string, error) {
	const base = "uniform sampler2D albedo_tex:source_color,"
	at := strings.Index(code, specularCascade)
	if at < 0 || strings.Count(code, specularCascade) != 1 || strings.Count(code, "void fragment()") != 1 ||
		strings.Count(code, "void vertex(){") != 1 || strings.Count(code, specularPrimaryVertex) != 1 ||
		strings.Count(code, currentVertexLighting) != 1 || strings.Count(code, "ALBEDO=") != 1 ||
		strings.Count(code, base) != 1 || strings.Count(code, "sampler2D albedo_tex") != 1 ||
		strings.Count(code, "texture(albedo_tex,") != 1 || strings.Contains(code, "display_rgb") ||
		strings.Contains(code, "current_specular_enabled") || strings.Contains(code, "current_secondary0") ||
		strings.Contains(code, "current_split_fog") || strings.Contains(code, "ALPHA=") ||
		strings.Contains(code, "discard") || strings.TrimSpace(code[at+len(specularCascade):]) != "}" {
		return "", errors.New("CURRENT Sun specular output requires its exact opaque single BASE primary cascade")
	}
	code = strings.Replace(code, base, "uniform sampler2D albedo_tex:", 1)
	code = strings.Replace(code, "void fragment()", spatialDisplayRGB+"void fragment()", 1)
	code = strings.Replace(code, specularCascade, specularCascade+"ALBEDO=display_rgb(ALBEDO);", 1)
	return withCurrentSecondary(code), nil
}

func currentSkinSpecularOutput(code string, part *spatialPart) (string, error) {
	return currentRetainedSpecularOutput(code, part, true)
}

func currentRetainedSpecularOutput(code string, part *spatialPart, hasBase bool) (string, error) {
	readers := 0
	if hasBase {
		readers = 1
	}
	if part == nil || part.currentLight == nil || part.currentLight.vertexDiffuse ||
		part.currentDecals != nil || part.currentEnvironment != nil ||
		strings.Count(code, specularCascade+"ALBEDO=display_rgb(ALBEDO);") != 1 ||
		strings.Count(code, "ALBEDO=") != 2 || strings.Count(code, "void fragment()") != 1 ||
		strings.Count(code, specularPrimaryVertex) != 1 || strings.Count(code, currentVertexLighting) != 1 ||
		strings.Count(code, "texture(albedo_tex,") != readers || strings.Contains(code, "source_color,") ||
		strings.Contains(code, "current_secondary0") || strings.Contains(code, "current_specular_enabled") {
		return "", unboundCurrentSpecular("secondary requires the retained MCS0 primary cascade")
	}
	part.currentLight.specularProgram = true
	return withCurrentSecondary(code), nil
}

func currentDecalSecondaryOutput(code, cascade string) (string, error) {
	if strings.Count(code, cascade+"ALBEDO=display_rgb(ALBEDO);") != 1 || strings.Count(code, currentVertexLighting) != 1 ||
		strings.Count(code, specularPrimaryVertex) != 1 || strings.Count(code, "ALBEDO=") != 2 ||
		strings.Contains(code, "current_secondary0") || strings.Contains(code, "source_color,") {
		return "", unboundCurrentSpecular("DECAL secondary lost its primary cascade or raw output")
	}
	return withCurrentSecondaryCascade(code, cascade), nil
}

func withCurrentSecondary(code string) string {
	return withCurrentSecondaryCascade(code, specularCascade)
}

func withCurrentSecondaryCascade(code, cascade string) string {
	code = strings.Replace(code, currentVertexLighting, currentVertexLighting+currentSpecularLighting, 1)
	code = strings.Replace(code, specularPrimaryVertex, specularPrimaryVertex+specularSecondaryVertex, 1)
	return strings.Replace(code, cascade, cascade+specularSecondary, 1)
}
