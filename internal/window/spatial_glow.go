//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"strings"

	"bonasusx5/internal/nap"
)

func spatialFilter(filter uint32) (string, error) {
	switch filter {
	case 0:
		return "filter_nearest", nil
	case 1:
		return "filter_linear", nil
	case 2, 5, 6:
		return "filter_linear_mipmap", nil
	case 3, 4:
		return "filter_nearest_mipmap", nil
	default:
		return "", fmt.Errorf("unbound source sampler %d", filter)
	}
}

func spatialSamplerWrap(clamp uint32) string {
	if clamp == 0 {
		return "repeat_disable"
	}
	return "repeat_enable"
}

func hasSpatialMap(sh *nap.RestShape, slot int) bool {
	return sh.Texturing != nil && slot >= 0 && slot < len(sh.Texturing.Textures) && sh.Texturing.Textures[slot].Enabled
}

func hasSpatialGlow(sh *nap.RestShape) bool {
	return hasSpatialMap(sh, 4)
}

func spatialGlow(sh *nap.RestShape) (string, string, error) {
	return spatialGlowReader(sh, false)
}

func spatialGlowReader(sh *nap.RestShape, retained bool) (string, string, error) {
	if !hasSpatialGlow(sh) || len(sh.TextureFiles) <= 4 || sh.TextureFiles[4] == "" {
		return "", "", errors.New("missing current GLOW texture")
	}
	t := sh.Texturing.Textures[4]
	if t.UVSet != 0 {
		return "", "", errors.New("GLOW requires an unreached coordinate stream")
	}
	filter, err := spatialFilter(t.Filter)
	if err != nil {
		return "", "", err
	}
	var uv, setup string
	if retained && t.HasTransform {
		if _, _, err = currentSpatialUVRows(t); err == nil {
			uv, setup, err = spatialReaderUVLayout(t.Clamp, true, "glow_tex", "glow", "UV")
		}
	} else {
		uv, setup, err = spatialTextureUV(t)
	}
	if err != nil {
		return "", "", err
	}
	if !t.HasTransform && (t.Clamp == 1 || t.Clamp == 2) {

		if t.Clamp == 1 {
			uv = "vec2(clamp(UV.x,0.5/float(textureSize(glow_tex,0).x),1.-0.5/float(textureSize(glow_tex,0).x)),UV.y)"
		} else {
			uv = "vec2(UV.x,clamp(UV.y,0.5/float(textureSize(glow_tex,0).y),1.-0.5/float(textureSize(glow_tex,0).y)))"
		}
	}
	if t.HasTransform && !retained {

		x, y, err := uvRows(t.Transform)
		if err != nil {
			return "", "", err
		}
		vec := func(v vec3) string {
			return fmt.Sprintf("vec3(%s,%s,%s)", shaderFloat(v.X), shaderFloat(v.Y), shaderFloat(v.Z))
		}
		setup = strings.Replace(setup, "uniform vec3 source_uv_x;uniform vec3 source_uv_y;", "const vec3 source_uv_x="+vec(x)+";const vec3 source_uv_y="+vec(y)+";", 1)
		rewrite := strings.NewReplacer("source_uv", "glow_uv", "albedo_tex", "glow_tex")
		uv, setup = rewrite.Replace(uv), rewrite.Replace(setup)
	}
	declaration := "uniform sampler2D glow_tex:source_color," + filter + "," + spatialSamplerWrap(t.Clamp) + ";" + setup
	apply := "vec3 glow_rgb=texture(glow_tex," + uv + ").rgb;ALBEDO=clamp(ALBEDO+glow_rgb,vec3(0.),vec3(1.));"
	return declaration, apply, nil
}
