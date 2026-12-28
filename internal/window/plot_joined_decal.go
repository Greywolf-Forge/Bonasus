//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"strings"

	"bonasusx5/internal/nap"
)

const joinedDecalSlot = 6

func joinedDecalBase(sh *nap.RestShape) (nap.RestShape, bool) {
	if sh.Texturing == nil || sh.Texturing.ApplyMode != 2 || len(sh.TextureFiles) <= joinedDecalSlot ||
		sh.TextureFiles[joinedDecalSlot] == "" || !hasSpatialMap(sh, joinedDecalSlot) || !hasSpatialMap(sh, 0) {
		return *sh, false
	}
	base := *sh
	texturing := *sh.Texturing
	texturing.Textures = append([]nap.NIFTextureDescriptorRaw(nil), texturing.Textures...)
	texturing.Textures[joinedDecalSlot] = nap.NIFTextureDescriptorRaw{}
	base.Texturing = &texturing
	base.TextureFiles = append([]string(nil), sh.TextureFiles...)
	base.TextureFiles[joinedDecalSlot] = ""
	return base, true
}

func joinedDecalShader(sh *nap.RestShape, code string, decal cachedTexture) (string, error) {
	t := sh.Texturing.Textures[joinedDecalSlot]
	if int(t.UVSet) >= len(sh.Data.UVSets) || t.HasTransform {
		return "", missingMaterialStage(joinedDecalSlot)
	}
	blended := sh.Alpha != nil && sh.Alpha.Flags&1 != 0
	if blended && (sh.Alpha.Flags>>1&15 != 6 || sh.Alpha.Flags>>5&15 != 7) {
		return "", missingMaterialStage(joinedDecalSlot)
	}
	filter, err := spatialFilter(t.Filter)
	if err != nil {
		return "", err
	}
	uv, setup, err := spatialReaderUV(t, "decal_tex", "decal", "UV")
	if err != nil {
		return "", err
	}
	cut := ""
	if sh.Alpha != nil {
		cut = spatialAlphaCut(sh.Alpha)
	}
	const (
		alpha    = "float alpha=v.a*source_color0.a;"
		base     = "uniform sampler2D albedo_tex:source_color,"
		fragment = "void fragment()"
	)
	reached := alpha + cut + " ALBEDO="
	if strings.Count(code, reached) != 1 || strings.Count(code, base) != 1 || strings.Count(code, fragment) != 1 ||
		strings.Contains(code, "display_rgb") {
		return "", errors.New("joined DECAL lost its vertex-lit BASE program")
	}
	pass := alpha
	if cut != "" {
		pass += strings.Replace(cut, "discard;", "alpha=0.;", 1)
	}
	if !blended {
		switch cut {
		case "":
			pass += "alpha=1.;"
		case "discard;":
		default:
			pass += "else alpha=1.;"
		}
	}
	pass += "vec4 d=texture(decal_tex," + uv + ");float over=d.a*source_color0.a;"
	if cut != "" {
		pass += strings.NewReplacer("alpha ", "over ", "discard;", "over=0.;").Replace(cut)
	}
	pass += "float cover=1.-(1.-alpha)*(1.-over);"
	if cut != "" {
		pass += "if(cover<=0.)discard;"
	}
	pass += "v.rgb=display_rgb(mix(v.rgb,d.rgb,over/max(cover,1e-6)));alpha=cover; ALBEDO="
	wrap := spatialSamplerWrap(t.Clamp)
	code = strings.Replace(code, base, "uniform sampler2D albedo_tex:", 1)
	code = strings.Replace(code, reached, pass, 1)
	code = strings.Replace(code, fragment, "uniform sampler2D decal_tex:"+filter+","+wrap+";"+setup+spatialDisplayRGB+"\n"+fragment, 1)
	return spatialMips(code, decal, int(t.Filter), "decal_tex", "decal", wrap), nil
}
