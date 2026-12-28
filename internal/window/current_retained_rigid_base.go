//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"strings"

	"bonasusx5/internal/nap"
)

func currentRetainedReplaceMap(sh *nap.RestShape) (int, error) {
	if sh == nil || !currentDefaultMaterial(sh) || sh.Bones != 0 || sh.SkinIssue != "" ||
		sh.Texturing == nil || sh.Texturing.ApplyMode != 0 || !currentSingleBaseReader(sh) ||
		len(sh.Texturing.Textures) == 0 || !sh.Texturing.Textures[0].Enabled {
		return -1, &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary retained REPLACE requires one rigid Map0"}}
	}
	base := sh.Texturing.Textures[0]
	if len(sh.Positions) == 0 || int(base.UVSet) >= len(sh.Data.UVSets) || len(sh.Data.UVSets[base.UVSet]) != len(sh.Positions) {
		return -1, &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary retained REPLACE lacks its selected authored UV stream"}}
	}
	if _, err := spatialBodyRaster(sh, false); err != nil {
		return -1, err
	}
	return 0, nil
}

func currentRetainedRigidBaseSource(sh *nap.RestShape) (int, error) {
	return currentRigidBaseMap(sh, false, rigidBaseWithoutEnv)
}

func currentRigidBaseMap(sh *nap.RestShape, capturedSampler bool, profile ordinaryBaseProfile) (int, error) {
	if sh == nil || sh.Bones != 0 || sh.SkinIssue != "" {
		return -1, &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary retained BASE requires its rigid LIGHT1/MCS0-or-2 primary"}}
	}
	if err := currentOrdinaryBaseMaterialPrimary(sh); err != nil {
		return -1, err
	}
	if len(sh.Data.Normals) != len(sh.Positions) ||
		(sh.Raster.Vertex.Vertex == 2 && len(sh.Data.VertexColors) != len(sh.Positions)) {
		return -1, &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary retained BASE lacks its reached NORMAL/COLOR0 input"}}
	}
	return currentOrdinaryBaseMaterialMapReaders(sh, profile, capturedSampler)
}

func currentOrdinaryBaseMaterialSource(sh *nap.RestShape) (int, error) {
	if err := currentOrdinaryBaseMaterialPrimary(sh); err != nil {
		return -1, err
	}
	return currentOrdinaryBaseMaterialMap(sh)
}

func currentOrdinaryBaseMaterialPrimary(sh *nap.RestShape) error {
	if sh == nil || !currentDefaultMaterial(sh) || sh.Raster.Vertex == nil || sh.Raster.Vertex.Light != 1 ||
		(sh.Raster.Vertex.Vertex != 0 && sh.Raster.Vertex.Vertex != 2) ||
		sh.Material == nil || !currentRigidSpecularQualified(sh) {
		return &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary BASE material requires its LIGHT1/MCS0-or-2 primary"}}
	}
	if _, err := spatialBodyRaster(sh, false); err != nil {
		return err
	}
	_, _, err := spatialBlend(sh.Alpha)
	return err
}

func currentOrdinaryBaseMaterialMap(sh *nap.RestShape) (int, error) {
	return currentOrdinaryBaseMaterialMapReaders(sh, baseOnly, false)
}

type ordinaryBaseProfile uint8

const (
	baseOnly ordinaryBaseProfile = iota
	rigidBaseWithoutEnv
	rigidLayersWithoutEnv
	skinBaseWithoutEnv
)

func currentOrdinaryBaseMaterialMapReaders(sh *nap.RestShape, profile ordinaryBaseProfile, capturedSampler bool) (int, error) {
	if profile == rigidLayersWithoutEnv {
		if !capturedSampler || !hasSpatialMap(sh, 0) || (!hasSpatialMap(sh, 1) && !hasSpatialMap(sh, 2)) {
			return -1, &refusedMaterial{nap.UnsupportedCurrent{Operation: "retained layers require their physical BASE and DARK or DETAIL"}}
		}
		if _, err := currentBaseLayerUV(sh); err != nil {
			return -1, err
		}
	}
	if sh.Texturing == nil {
		return -1, nil
	}

	if sh.Texturing.ApplyMode != 2 || len(sh.Texturing.Textures) == 0 {
		return -1, &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary retained BASE requires its MODULATE Map0"}}
	}
	for slot, descriptor := range sh.Texturing.Textures {
		if (slot == 1 || slot == 2) && profile == rigidLayersWithoutEnv || slot == 5 && profile == rigidBaseWithoutEnv ||
			slot == 3 && (profile == rigidBaseWithoutEnv || profile == skinBaseWithoutEnv) {
			continue
		}
		if slot != 0 && descriptor.Enabled {
			return -1, &refusedMaterial{nap.UnsupportedCurrent{Operation: fmt.Sprintf("ordinary retained BASE reached another material reader at Map%d (profile %d, captured %t)", slot, profile, capturedSampler)}}
		}
	}
	base := sh.Texturing.Textures[0]
	if !base.Enabled {

		return -1, nil
	}
	if !capturedSampler && (base.Filter != 2 || (base.Clamp != 0 && base.Clamp != 3)) {
		return -1, &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary retained BASE requires its enabled Filter2/Clamp0-or-3 Map0"}}
	}
	if int(base.UVSet) >= len(sh.Data.UVSets) || len(sh.Data.UVSets[base.UVSet]) != len(sh.Positions) {
		return -1, &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary retained BASE lacks its selected authored UV stream"}}
	}
	return 0, nil
}

func currentRetainedRigidBaseShader(sh *nap.RestShape, part *spatialPart, fw, fh int) (string, int, error) {
	return (*shaderTextCache)(nil).currentRetainedRigidBaseShader(sh, part, fw, fh)
}

func (cache *shaderTextCache) currentRetainedRigidBaseShader(sh *nap.RestShape, part *spatialPart, fw, fh int) (string, int, error) {
	return cache.selectRetainedRigidBaseShader(sh, part, fw, fh, false, nil)
}

func (cache *shaderTextCache) selectRetainedRigidBaseShader(sh *nap.RestShape, part *spatialPart, fw, fh int, deferStreams bool, layers *currentBaseLayers) (string, int, error) {
	slot, err := currentRigidBaseMap(sh, part != nil && part.currentSampler.observed, layers.profile())
	if err != nil {
		return "", slot, err
	}
	code, err := cache.currentOrdinaryBaseMaterialProgram(sh, part, fw, fh, slot)
	if err != nil {
		return "", slot, err
	}
	if layers != nil {
		code, err = layers.program(code, sh, part)
		if err == nil && !deferStreams {
			err = packCurrentBaseLayerUV(sh, part)
		}
		if err != nil {
			return "", slot, err
		}
	}
	if !deferStreams {
		packCurrentPrimaryStreams(sh, part, nil)
	}
	return code, slot, nil
}

func currentOrdinaryBaseMaterialShader(sh *nap.RestShape, part *spatialPart, fw, fh int) (string, int, error) {
	slot, err := currentOrdinaryBaseMaterialSource(sh)
	if err != nil {
		return "", slot, err
	}
	code, err := currentOrdinaryBaseMaterialProgram(sh, part, fw, fh, slot)
	return code, slot, err
}

func currentOrdinaryBaseMaterialProgram(sh *nap.RestShape, part *spatialPart, fw, fh, slot int) (string, error) {
	return (*shaderTextCache)(nil).currentOrdinaryBaseMaterialProgram(sh, part, fw, fh, slot)
}

func (cache *shaderTextCache) currentOrdinaryBaseMaterialProgram(sh *nap.RestShape, part *spatialPart, fw, fh, slot int) (string, error) {
	if part == nil || part.currentLight != nil || part.currentDecals != nil || part.currentEnvironment != nil || part.currentProgram != nil {
		return "", errors.New("ordinary retained BASE requires a fresh prepared material")
	}
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return "", err
	}
	code, _, err := spatialSurfaceShaderReaderSamplerInputs(sh, [3]float32{}, raster, spatialCurrentPrimary, false, slot, false, len(sh.Data.UVSets), true, part.observedBaseSampler())
	if err != nil {
		return "", err
	}

	key := shaderTextKey{source: code, fw: fw, fh: fh, base: slot >= 0}
	if sh.Alpha != nil {
		key.flags = sh.Alpha.Flags
	}
	code, err = cache.emit(key, func() (string, error) {
		primary := emitCurrentPrimaryShader(key.source, part, fw, fh)
		return currentRetainedBaseOutput(primary, sh.Alpha, key.base)
	})
	if err != nil {
		return "", err
	}
	part.currentLight = &currentRigidLight{vertexDiffuse: sh.Raster.Vertex.Vertex == 2}
	return code, nil
}

func currentRetainedBaseOutput(code string, alpha *nap.NIFAlphaPropertyRaw, hasBase bool) (string, error) {
	return currentRetainedBaseOutputProfile(code, alpha, hasBase, false)
}

func currentRetainedBaseOutputProfile(code string, alpha *nap.NIFAlphaPropertyRaw, hasBase, split bool) (string, error) {
	mode, output, err := spatialBlend(alpha)
	if err != nil {
		return "", err
	}
	const declaration = "uniform sampler2D albedo_tex:source_color,"
	const cascade = "ALBEDO=fog*v.rgb*current_primary0.rgb;"
	count := 0
	if hasBase {
		count = 1
	}
	at := strings.Index(code, cascade)
	if at < 0 || strings.Count(code, cascade) != 1 || strings.Count(code, "void fragment()") != 1 ||
		strings.Count(code, declaration) != count || strings.Count(code, "texture(albedo_tex,") != count ||
		strings.Count(code, "uniform sampler2D albedo_tex:") != count ||
		strings.Contains(code, "current_split_fog") != split ||
		(split && strings.Count(code, "uniform bool current_split_fog=true;") != 1) ||
		strings.TrimSpace(code[at+len(cascade):]) != output+"}" {
		return "", errors.New("ordinary retained BASE output differs from its single source cascade")
	}
	var buf [3]shaderEdit
	edits := buf[:0]
	if hasBase {
		edits = append(edits, shaderEdit{at: strings.Index(code, declaration) + len("uniform sampler2D albedo_tex:"), remove: len("source_color,")})
	}
	if mode == "blend_mix" {
		if strings.Contains(code, "display_rgb(") || strings.Count(code, "ALBEDO=") != 1 {
			return "", errors.New("ordinary retained MIX already has an output transfer")
		}
		edits = append(edits, insertAt(strings.Index(code, "void fragment()"), spatialDisplayRGB), insertAt(at+len(cascade), "ALBEDO=display_rgb(ALBEDO);"))
	} else if spatialConvertsOutput(mode) {
		if strings.Count(code, "vec3 display_rgb(") != 1 || strings.Count(code, "ALBEDO=display_rgb(") != 1 ||
			strings.Count(code, "ALBEDO=") != 2 {
			return "", errors.New("ordinary retained additive program lost its one existing output transfer")
		}
	} else {
		return "", errors.New("ordinary retained BASE has an unqualified output mode")
	}
	if len(edits) == 0 {
		return code, nil
	}
	return editShaderText(code, edits...), nil
}
