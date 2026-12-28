//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"strings"

	"bonasusx5/internal/nap"
)

func currentUnlitVertexShader(sh *nap.RestShape, reachedUVSets, fw, fh int) (string, int, error) {
	return currentUnlitVertexShaderSource(sh, reachedUVSets, fw, fh, true)
}

func currentUnlitVertexShaderSource(sh *nap.RestShape, reachedUVSets, fw, fh int, hasBase bool) (string, int, error) {
	return currentUnlitShaderSource(sh, reachedUVSets, fw, fh, hasBase, currentUnlitMIXGreaterZero, nil)
}

func currentUnlitParticleShader(sh *nap.RestShape, fw, fh int) (string, int, error) {
	return currentUnlitShaderSource(sh, 1, fw, fh, true, currentUnlitType2Alpha, nil)
}

type currentUnlitAlphaScope uint8

const (
	currentUnlitMIXGreaterZero currentUnlitAlphaScope = iota
	currentUnlitType2Alpha
	currentUnlitGeneratedAlpha
)

func currentUnlitShaderSource(sh *nap.RestShape, reachedUVSets, fw, fh int, hasBase bool, scope currentUnlitAlphaScope, sampler *CurrentOrdinarySampler) (string, int, error) {
	if sh == nil || sh.Shader != "" || sh.Bones != 0 || sh.SkinIssue != "" ||
		sh.Raster.Vertex == nil || sh.Raster.Vertex.Light != 0 || sh.Raster.Vertex.Vertex != 1 ||
		sh.Texturing == nil || sh.Texturing.ApplyMode != 2 || len(sh.Texturing.Textures) == 0 {
		return "", 0, &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary unlit material requires LIGHT0/MCS1 MODULATE BASE"}}
	}
	if sh.Specular != nil && sh.Specular.Flags&1 != 0 {
		return "", 0, &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary unlit BASE has no qualified secondary specular stage"}}
	}

	for slot, descriptor := range sh.Texturing.Textures {
		if slot != 0 && descriptor.Enabled {
			return "", 0, &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary unlit BASE reached another material stage"}}
		}
	}
	base := sh.Texturing.Textures[0]
	if !base.Enabled {
		return "", 0, &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary unlit material requires its reached BASE Map"}}
	}
	slot := -1
	if hasBase {

		linearWrap := base.Filter == 1 && base.Clamp == 3
		mipFilter := base.Filter == 2 && (base.Clamp == 0 || base.Clamp == 3)
		if base.UVSet != 0 || sampler == nil && !linearWrap && !mipFilter {
			return "", 0, &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary unlit BASE requires UV0 and Filter1/Clamp3 or Filter2/Clamp0-or-3"}}
		}
		slot = 0
	}

	mode, _, err := spatialBlend(sh.Alpha)
	if err != nil {
		return "", 0, err
	}
	if sh.Alpha == nil || sh.Alpha.Flags&1 == 0 {
		return "", 0, &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary unlit BASE requires its enabled physical Alpha blend"}}
	}
	testOn := sh.Alpha.Flags&(1<<9) != 0
	greaterZero := testOn && (sh.Alpha.Flags>>10)&7 == 4 && sh.Alpha.Threshold == 0
	weighted := false
	switch scope {
	case currentUnlitMIXGreaterZero:
		if mode != "blend_mix" || !greaterZero {
			return "", 0, &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary unlit BASE requires SRC_ALPHA/INV_SRC_ALPHA and GREATER-zero alpha test"}}
		}
	case currentUnlitGeneratedAlpha:

		if !hasBase || reachedUVSets != 1 || mode != "blend_mix" || !testOn || (sh.Alpha.Flags>>10)&7 != 5 || sh.Alpha.Threshold != 0 {
			return "", 0, &refusedMaterial{nap.UnsupportedCurrent{Operation: "generated COLOR0 BASE requires MIX and NOTEQUAL-zero alpha test"}}
		}
	case currentUnlitType2Alpha:

		weighted = spatialWeightedOutput(sh)
		if !hasBase || reachedUVSets != 1 ||
			(!weighted && (mode != "blend_mix" || testOn && !greaterZero)) {
			return "", 0, &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary unlit Type2 BASE requires MIX with disabled or GREATER-zero alpha test, or source factors"}}
		}
	default:
		return "", 0, &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary unlit BASE has no admitted Alpha scope"}}
	}
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return "", 0, err
	}
	code, slot, err := spatialSurfaceShaderReaderSamplerInputs(sh, [3]float32{}, raster, spatialCurrentUnlitVertex, false, slot, false, reachedUVSets, true, sampler)
	if err != nil {
		return "", 0, err
	}

	code = mapSpatialMaterial(code, fw, fh, false, true, false)
	if weighted {

		code, err = currentAdditiveBaseOutputAlpha(code, sh.Alpha, spatialCurrentUnlitVertex)
	} else {
		code, err = currentUnlitVertexOutput(code, hasBase)
	}
	return code, slot, err
}

func currentUnlitVertexBaseOutput(code string) (string, error) {
	return currentUnlitVertexOutput(code, true)
}

func currentUnlitVertexOutput(code string, hasBase bool) (string, error) {
	const sampler = "uniform sampler2D albedo_tex:source_color,"
	const cascade = "ALBEDO=fog*source_color0.rgb*v.rgb*vec3(1.0);"
	count := 0
	if hasBase {
		count = 1
	}
	if strings.Count(code, sampler) != count || strings.Count(code, cascade) != 1 ||
		strings.Count(code, "sampler2D albedo_tex") != count || strings.Count(code, "texture(albedo_tex,") != count ||
		(!hasBase && strings.Count(code, "vec4 v=vec4(1.0);") != 1) ||
		strings.Count(code, "void fragment()") != 1 || strings.Count(code, "ALBEDO=") != 1 ||
		strings.Count(code, "ALPHA=alpha;") != 1 || strings.Contains(code, "display_rgb") {
		return "", errors.New("ordinary unlit output requires one BASE/COLOR0/Type1 MIX cascade")
	}
	code = strings.Replace(code, sampler, "uniform sampler2D albedo_tex:", 1)
	code = strings.Replace(code, "void fragment()", spatialDisplayRGB+"void fragment()", 1)
	return strings.Replace(code, cascade, "ALBEDO=display_rgb(fog*source_color0.rgb*v.rgb*vec3(1.0));", 1), nil
}
