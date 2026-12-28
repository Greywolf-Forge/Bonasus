//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"strings"

	"bonasusx5/internal/nap"
)

func currentRawBaseOutputSource(sh *nap.RestShape) bool {
	if sh == nil || sh.Shader != "" || sh.Bones != 0 || sh.SkinIssue != "" ||
		sh.Raster.Vertex == nil || sh.Raster.Vertex.Vertex != 0 || sh.Raster.Vertex.Light != 1 ||
		sh.Material == nil || sh.Texturing == nil || sh.Texturing.ApplyMode != 2 {
		return false
	}
	if sh.Alpha != nil && sh.Alpha.Flags&0x201 != 0 {
		return false
	}
	if sh.Specular == nil || sh.Specular.Flags&1 != 0 {
		return false
	}
	if len(sh.Texturing.Textures) == 0 || len(sh.TextureFiles) == 0 || sh.TextureFiles[0] == "" {
		return false
	}
	base := sh.Texturing.Textures[0]
	if !base.Enabled || base.SourceTexture < 0 || base.Filter != 2 {
		return false
	}
	for i, descriptor := range sh.Texturing.Textures {
		if i != 0 && descriptor.Enabled {
			return false
		}
	}
	for i, name := range sh.TextureFiles {
		if i != 0 && name != "" {
			return false
		}
	}
	return true
}

func currentRawBaseOutput(sh *nap.RestShape, code string) (string, error) {
	if !currentRawBaseOutputSource(sh) {
		return code, nil
	}
	const base = "uniform sampler2D albedo_tex:source_color,"
	const cascade = "ALBEDO=fog*v.rgb*current_primary0.rgb;"
	at := strings.Index(code, cascade)
	if at < 0 || strings.Count(code, cascade) != 1 || strings.Count(code, "void fragment()") != 1 ||
		strings.Count(code, "ALBEDO=") != 1 || strings.Count(code, base) != 1 ||
		strings.Count(code, "sampler2D albedo_tex") != 1 || strings.Count(code, "texture(albedo_tex,") != 1 ||
		strings.Contains(code, "display_rgb") || strings.Contains(code, "current_specular_enabled") ||
		strings.Contains(code, "current_secondary0") || strings.Contains(code, "ALPHA=") ||
		strings.Contains(code, "discard") || strings.TrimSpace(code[at+len(cascade):]) != "}" {
		return "", errors.New("CURRENT raw BASE output requires its exact single BASE sampler and opaque SPECULAR-off cascade")
	}
	code = strings.Replace(code, base, "uniform sampler2D albedo_tex:", 1)
	code = strings.Replace(code, "void fragment()", spatialDisplayRGB+"void fragment()", 1)
	return strings.Replace(code, cascade, cascade+"ALBEDO=display_rgb(ALBEDO);", 1), nil
}
