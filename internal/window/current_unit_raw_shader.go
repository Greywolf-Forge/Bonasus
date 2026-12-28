//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"fmt"
	"strings"
)

const unitSourcePosition = "POSITION = vec4(unit_source_clip.x,-unit_source_clip.y,unit_source_clip.w-(1.-CLIP_SPACE_FAR)*unit_source_clip.z,unit_source_clip.w);"

func (p *currentUnitRawSkinProgram) shaderVertex() (declarations, body string) {
	declarations = fmt.Sprintf(`
uniform vec4 unit_bone_rows[%d];
vec4 unit_skin_row(int row, ivec4 address, vec4 weights) {
    vec4 r = weights.y * unit_bone_rows[address.y + row];
    r = weights.x * unit_bone_rows[address.x + row] + r;
    r = weights.z * unit_bone_rows[address.z + row] + r;
    return weights.w * unit_bone_rows[address.w + row] + r;
}
`, p.rows)
	body = `
    vec4 source_position = vec4(VERTEX.x, -VERTEX.z, VERTEX.y, 1.);
    vec3 source_normal = CUSTOM0.xyz;
    vec4 source_indices = CUSTOM3.zyxw;
    ivec4 address = ivec4(floor(source_indices.zyxw * 765.005859375 + vec4(0.5)));
    vec4 weights = vec4(CUSTOM1.xyz, 0.);
    weights.w = ((1. - weights.x) - weights.y) - weights.z;
    vec4 row0 = unit_skin_row(0, address, weights);
    vec4 row1 = unit_skin_row(1, address, weights);
    vec4 row2 = unit_skin_row(2, address, weights);
    vec3 source_world = vec3(dot(source_position, row0), dot(source_position, row1), dot(source_position, row2));
    vec3 skin_normal = vec3(dot(source_normal, row0.xyz), dot(source_normal, row1.xyz), dot(source_normal, row2.xyz));
    vec3 unit_skin_normal = skin_normal * inversesqrt(dot(skin_normal, skin_normal));
    VERTEX = vec3(source_world.x, source_world.z, -source_world.y);
`
	if p.fog {

		declarations += "uniform vec4 unit_fow_rows[2];varying vec2 unit_fow_uv;\n"
		body += "unit_fow_uv=vec2(dot(vec4(source_world,1.),unit_fow_rows[0]),dot(vec4(source_world,1.),unit_fow_rows[1]));\n"
	}
	if p.mech {

		declarations += "uniform vec4 unit_viewproj_rows[4];\n"
		body += `
    vec4 unit_source_world = vec4(source_world,1.);
    vec4 unit_source_clip = vec4(dot(unit_source_world,unit_viewproj_rows[0]),dot(unit_source_world,unit_viewproj_rows[1]),dot(unit_source_world,unit_viewproj_rows[2]),dot(unit_source_world,unit_viewproj_rows[3]));
    ` + unitSourcePosition + "\n"

		declarations += "uniform vec4 unit_decal_rows[2];varying vec2 unit_decal_uv;\n"
		body += "unit_decal_uv=vec2(dot(vec4(UV,1.,1.),unit_decal_rows[0]),dot(vec4(UV,1.,1.),unit_decal_rows[1]));\n"
	}
	if p.gloss {

		declarations += "uniform vec4 unit_invview_rows[3];varying vec2 unit_gloss_uv;\n"
		body += `
    vec3 unit_inverse_eye = vec3(unit_invview_rows[0].w,unit_invview_rows[1].w,unit_invview_rows[2].w);
` + unitSkinReflection
	}
	return declarations, body
}

const unitSkinReflection = `    vec3 unit_incident = source_world - unit_inverse_eye;
    unit_incident = unit_incident * inversesqrt(dot(unit_incident,unit_incident));
    float unit_reflection_dot = dot(unit_incident,unit_skin_normal);
    float unit_reflection_twice = unit_reflection_dot + unit_reflection_dot;
    vec2 unit_reflection = unit_skin_normal.xz * (-unit_reflection_twice) + unit_incident.xz;
    unit_gloss_uv = unit_reflection * vec2(0.5) + vec2(0.5);
`

func (p *currentUnitRawSkinProgram) instancedShader(code string, count int) (string, bool) {
	if p == nil || p.rows <= 0 || count < 2 || count > skinBatchWidth || p.rows > skinBatchMaxRows/count {
		return "", false
	}
	decl := fmt.Sprintf("uniform vec4 unit_bone_rows[%d];", p.rows)
	const start = "ivec4 address = ivec4(floor(source_indices.zyxw * 765.005859375 + vec4(0.5)));"
	if strings.Count(code, decl) != 1 || strings.Count(code, start) != 1 {
		return "", false
	}
	code = strings.Replace(code, decl, fmt.Sprintf("uniform vec4 unit_bone_rows[%d];", p.rows*count), 1)
	return strings.Replace(code, start, start+fmt.Sprintf("\n    address += ivec4(INSTANCE_ID * %d);", p.rows), 1), true
}

func (p *currentUnitRawSkinProgram) poseShader(code string, count int) (string, bool) {
	if p == nil || count < 1 || count > skinBatchWidth || p.rows <= 0 || p.rows > skinBatchMaxRows/2/count {
		return "", false
	}
	const begin = "vec4 unit_skin_row(int row, ivec4 address, vec4 weights) {"
	idx := strings.Index(code, begin)
	if idx < 0 {
		return "", false
	}
	n := strings.Index(code[idx:], "\n}")
	if n < 0 {
		return "", false
	}
	end := idx + n + 2
	fn := code[idx:end]
	if strings.Count(fn, "unit_bone_rows[") != 4 {
		return "", false
	}
	previous := strings.NewReplacer("unit_bone_rows[", "unit_previous_rows[", "unit_skin_row(", "unit_previous_row(").Replace(fn)
	current := strings.Replace(fn, "unit_skin_row(", "unit_current_row(", 1)
	return code[:idx] + fmt.Sprintf("uniform vec4 unit_previous_rows[%d];\nglobal uniform vec4 x5_unit_clock;\nuniform vec3 unit_pose_id;\n", p.rows*count) + current + "\n" + previous + `
vec4 unit_skin_row(int row, ivec4 address, vec4 weights) {
    vec4 present = unit_current_row(row, address, weights);
    float unit_pose_mix = x5_unit_clock.w;
    if (unit_pose_mix >= 1.0 || x5_unit_clock.xyz != unit_pose_id) { return present; }
    vec4 previous = unit_previous_row(row, address, weights);
    return mix(previous, present, unit_pose_mix);
}` + code[end:], true
}
