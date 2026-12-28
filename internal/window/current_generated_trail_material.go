//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"strings"

	"bonasusx5/internal/nap"
)

const currentTrailVertexLighting = `
uniform vec3 current_emissive;
uniform vec3 current_light_ambient;
varying vec4 current_primary0;
vec4 current_trail_primary(vec4 vertex_rgba) {
    return vec4(clamp(current_emissive + vertex_rgba.rgb*current_light_ambient,vec3(0.0),vec3(1.0)),clamp(vertex_rgba.a,0.0,1.0));
}
`

func currentGeneratedTrailShader(draw *nap.CurrentGeneratedTexturedDraw, fw, fh int, hasBase bool) (string, int, error) {
	if draw == nil || !draw.IsUnitTrail() {
		return "", 0, errors.New("trail material lacks its sealed constructor profile")
	}
	sh := &draw.Shape
	if draw.Normals != nil || sh.Data.HasNormals || sh.Data.Normals != nil ||
		sh.Shader != "" || sh.Bones != 0 || sh.SkinIssue != "" || sh.Material == nil ||
		sh.Raster.Vertex == nil || sh.Raster.Vertex.Light != 1 || sh.Raster.Vertex.Vertex != 2 ||
		sh.Texturing == nil || sh.Texturing.ApplyMode != 2 || len(sh.Texturing.Textures) != 7 ||
		sh.Alpha == nil || sh.Alpha.Flags != 0x12ed || sh.Alpha.Threshold != 0 {
		return "", 0, &nap.UnsupportedCurrent{Operation: "trail material changed its NULL NORMAL/LIGHT1/MCS2 BASE profile"}
	}
	if sh.Specular != nil && sh.Specular.Flags&1 != 0 {
		return "", 0, &nap.UnsupportedCurrent{Operation: "trail no-normal material reached a secondary specular stage"}
	}
	base := sh.Texturing.Textures[0]
	if !base.Enabled || base.UVSet != 0 || base.HasTransform || base.Filter != 1 || base.Clamp != 3 {
		return "", 0, &nap.UnsupportedCurrent{Operation: "trail BASE lost its source UV0/Filter1/Clamp3"}
	}
	slot := -1
	if hasBase {
		slot = 0
	}
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return "", 0, err
	}
	code, slot, err := spatialSurfaceShaderReaderUVInputs(sh, [3]float32{}, raster, spatialCurrentPrimary, false, slot, false, 1, true)
	if err != nil {
		return "", 0, err
	}
	code = strings.Replace(code, "void fragment()", currentTrailVertexLighting+"void fragment()", 1)
	code = mapSpatialMaterial(code, fw, fh, false, false, false)
	code = strings.Replace(code, "void vertex(){", "void vertex(){current_primary0=current_trail_primary(CUSTOM3);", 1)
	code, err = currentTrailPrimaryOutput(code, hasBase)
	return code, slot, err
}

func currentTrailPrimaryOutput(code string, hasBase bool) (string, error) {
	const sampler = "uniform sampler2D albedo_tex:source_color,"
	const cascade = "ALBEDO=fog*v.rgb*current_primary0.rgb;"
	count := 0
	if hasBase {
		count = 1
	}
	if strings.Count(code, sampler) != count || strings.Count(code, "sampler2D albedo_tex") != count ||
		strings.Count(code, "texture(albedo_tex,") != count || strings.Count(code, cascade) != 1 ||
		strings.Count(code, "void fragment()") != 1 || strings.Count(code, "ALBEDO=") != 1 ||
		strings.Count(code, "ALPHA=alpha;") != 1 || strings.Contains(code, "display_rgb") ||
		strings.Contains(code, "CUSTOM0") || strings.Contains(code, "current_normal") ||
		(!hasBase && strings.Count(code, "vec4 v=vec4(1.0);") != 1) {
		return "", errors.New("trail output lost its literal BASE/primary/Type1 MIX cascade")
	}
	code = strings.Replace(code, sampler, "uniform sampler2D albedo_tex:", 1)
	code = strings.Replace(code, "void fragment()", spatialDisplayRGB+"void fragment()", 1)
	return strings.Replace(code, cascade, cascade+"ALBEDO=display_rgb(ALBEDO);", 1), nil
}

func (l *Land) publishCurrentTrailLight(sh *nap.RestShape, part *spatialPart, bound nap.CurrentBoundLight) error {
	if sh == nil || sh.Material == nil || part == nil || part.currentLight == nil {
		return errors.New("trail lighting lost its reached physical material")
	}
	current := part.currentLight
	light, err := current.fixedFunctionSun(bound.State)
	if err != nil {
		return err
	}
	initialized, err := current.beginLight(bound)
	if err != nil {
		return err
	}
	s := scene{w: l.window}
	if !initialized || current.sun != light {
		ambient := light.Ambient
		if !light.Enabled {
			ambient = [3]float32{}
		}
		part.currentParameter(&s, "current_light_ambient", vec3{ambient[0], ambient[1], ambient[2]})
	}
	emissive := sh.Material.Emissive
	if !initialized || current.emissive != emissive {
		part.currentParameter(&s, "current_emissive", vec3{emissive.X, emissive.Y, emissive.Z})
	}
	if s.err != nil {
		return s.err
	}
	current.sun, current.emissive, current.issue = light, emissive, ""
	current.completeLight()
	return nil
}
