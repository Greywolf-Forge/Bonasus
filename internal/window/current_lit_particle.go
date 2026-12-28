//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"strings"

	"bonasusx5/internal/nap"
)

const currentParticlePrimaryCall = "current_primary(vec3(CUSTOM0.x,-CUSTOM0.z,CUSTOM0.y),CUSTOM3)"

func currentLitParticleShader(sh *nap.RestShape, part *spatialPart, fw, fh int) (string, int, error) {
	return currentLitParticleShaderWithSampler(sh, part, fw, fh, nil)
}

func currentLitParticleShaderWithSampler(sh *nap.RestShape, part *spatialPart, fw, fh int, sampler *CurrentOrdinarySampler) (string, int, error) {
	return (*shaderTextCache)(nil).litParticleShader(sh, part, fw, fh, sampler)
}

func (cache *shaderTextCache) litParticleShader(sh *nap.RestShape, part *spatialPart, fw, fh int, sampler *CurrentOrdinarySampler) (string, int, error) {
	if part == nil || part.currentLight != nil || part.currentProgram != nil ||
		part.currentDecals != nil || part.currentEnvironment != nil {
		return "", 0, &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary lit particle requires an unbound primary material"}}
	}
	if sh == nil || sh.Shader != "" || sh.Bones != 0 || sh.SkinIssue != "" ||
		sh.Raster.Vertex == nil || sh.Raster.Vertex.Light != 1 ||
		(sh.Raster.Vertex.Vertex != 0 && sh.Raster.Vertex.Vertex != 2) ||
		sh.Material == nil || sh.Texturing == nil || sh.Texturing.ApplyMode != 2 || len(sh.Texturing.Textures) == 0 {
		return "", 0, &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary lit particle requires LIGHT1/MCS0-or-2 MODULATE BASE"}}
	}
	if sh.Specular != nil && sh.Specular.Flags&1 != 0 {
		return "", 0, &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary lit particle has no qualified secondary specular stage"}}
	}

	glow := hasSpatialGlow(sh)
	if glow {
		if err := currentLitParticleGlowSource(sh); err != nil {
			return "", 0, err
		}
	}
	for slot, descriptor := range sh.Texturing.Textures {
		if slot != 0 && !(glow && slot == 4) && descriptor.Enabled {
			return "", 0, &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary lit particle reached another material stage"}}
		}
	}
	base := sh.Texturing.Textures[0]

	if !base.Enabled || base.UVSet != 0 || sampler == nil && (base.Filter != 2 || (base.Clamp != 0 && base.Clamp != 3)) {
		return "", 0, &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary lit particle requires physical UV0, Filter2 and Clamp0/3"}}
	}
	mode, _, err := spatialBlend(sh.Alpha)
	if err != nil {
		return "", 0, err
	}

	weighted := spatialWeightedOutput(sh)
	testOn := sh.Alpha != nil && sh.Alpha.Flags&(1<<9) != 0
	oneOne := litParticleOneOne(sh)
	if sh.Alpha == nil || sh.Alpha.Flags&1 == 0 ||
		(!oneOne && !weighted && mode != "blend_mix") ||
		(!weighted && testOn && (sh.Alpha.Flags>>10)&7 != 4) {
		return "", 0, &refusedMaterial{nap.UnsupportedCurrent{Operation: fmt.Sprintf("ordinary lit particle unsupported blend MCS%d alpha=%+v textures=%q", sh.Raster.Vertex.Vertex, sh.Alpha, sh.TextureFiles)}}
	}
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return "", 0, err
	}

	code, slot, err := spatialSurfaceShaderReaderSamplerInputs(sh, [3]float32{}, raster, spatialCurrentPrimary, glow, 0, false, 1, true, sampler)
	if err != nil {
		return "", 0, err
	}

	key := shaderTextKey{stage: particlePrimaryText, source: code, fw: fw, fh: fh, flags: sh.Alpha.Flags, threshold: sh.Alpha.Threshold}
	if glow {
		key.stage = particleGlowText
	} else if oneOne {
		key.stage = particleOneOneText
	}
	code, err = cache.emit(key, func() (string, error) {
		program := emitCurrentPrimaryShader(key.source, part, fw, fh)
		const input = "current_primary0=current_primary(CUSTOM0.xyz,CUSTOM3);"
		if strings.Count(program, input) != 1 {
			return "", errors.New("ordinary lit particle requires the shared source primary input")
		}
		program = strings.Replace(program, input, "current_primary0="+currentParticlePrimaryCall+";", 1)
		switch {
		case glow:
			return currentLitParticleGlowOutput(program)
		case oneOne:
			result, err := currentRetainedBaseOutput(program, sh.Alpha, true)
			if err != nil {
				return "", err
			}
			return result, sourceDisplayOrdinaryOneOneCodePostcondition(result, sh.Alpha)
		case weighted:
			return currentOrdinaryAdditiveBaseOutputAlpha(program, sh.Alpha)
		default:
			return currentOrdinaryEnvironmentBaseOutput(program, nil)
		}
	})
	if err != nil {
		return "", 0, err
	}

	part.currentLight = &currentRigidLight{vertexDiffuse: sh.Raster.Vertex.Vertex == 2}
	return code, slot, nil
}
