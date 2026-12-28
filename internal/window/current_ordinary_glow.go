//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func unboundCurrentOrdinaryGlow(reason string) error {
	return &refusedMaterial{nap.UnsupportedCurrent{Operation: "CURRENT ordinary GLOW: " + reason}}
}

func currentOrdinaryGlowSource(sh *nap.RestShape) (int, error) {
	return currentGlowSource(sh, false)
}

func currentGlowSource(sh *nap.RestShape, withoutEnvironment bool) (int, error) {
	if sh == nil || sh.Shader != "" || sh.Bones != 0 || sh.SkinIssue != "" ||
		sh.Raster.Vertex == nil || sh.Raster.Vertex.Vertex != 0 || sh.Material == nil {
		return -1, unboundCurrentOrdinaryGlow("requires a rigid MCS0 primary")
	}
	emissive := currentOrdinaryLightlessProgram(sh)
	noNormals := emissive && !sh.Data.HasNormals && len(sh.Data.Normals) == 0
	if len(sh.Positions) == 0 || !noNormals && len(sh.Data.Normals) != len(sh.Positions) ||
		len(sh.Data.VertexColors) != 0 && len(sh.Data.VertexColors) != len(sh.Positions) {
		return -1, unboundCurrentOrdinaryGlow("incomplete source NORMAL or COLOR0")
	}

	if emissive {
		if sh.Specular == nil || sh.Material.Ambient != (nap.NIFVec3{}) || sh.Material.Diffuse != (nap.NIFVec3{}) {
			return -1, unboundCurrentOrdinaryGlow("LIGHT0 needs a light-independent primary and observed secondary state")
		}
		if _, err := currentRigidEmissionMaterial(nil, sh); err != nil {
			return -1, err
		}
	} else if sh.Raster.Vertex.Light != 1 {
		return -1, unboundCurrentOrdinaryGlow("unsupported primary lighting selector")
	} else if withoutEnvironment && !currentRigidSpecularQualified(sh) {
		if err := currentSpecularMaterial(sh, false); err != nil {
			return -1, err
		}
	} else {

		if math.Float32bits(sh.Material.Glossiness) >= 0x7f800000 {
			return -1, unboundCurrentOrdinaryGlow("requires finite nonnegative Power")
		}
		if sh.Material.Specular != (nap.NIFVec3{}) && (sh.Specular == nil || sh.Specular.Flags&1 != 0) {
			return -1, unboundCurrentOrdinaryGlow("nonblack material Specular requires a disabled secondary or its own pass")
		}
	}
	if sh.Texturing == nil || sh.Texturing.ApplyMode != 2 || len(sh.Texturing.Textures) <= 4 || len(sh.TextureFiles) <= 4 {
		return -1, unboundCurrentOrdinaryGlow("requires the authored MODULATE BASE/GLOW readers")
	}
	for slot, descriptor := range sh.Texturing.Textures {
		if slot != 0 && slot != 4 && (slot != 3 || !withoutEnvironment) && descriptor.Enabled {
			return -1, unboundCurrentOrdinaryGlow(fmt.Sprintf("additional enabled stage %d requires its source program", slot))
		}
	}
	for _, slot := range []int{0, 4} {
		descriptor := sh.Texturing.Textures[slot]
		if !descriptor.Enabled || descriptor.SourceTexture < 0 || sh.TextureFiles[slot] == "" {
			return -1, unboundCurrentOrdinaryGlow("requires real BASE and GLOW descriptors")
		}
		if descriptor.UVSet != 0 || descriptor.Filter != 2 || descriptor.Clamp != 3 && descriptor.Clamp != 0 {
			return -1, unboundCurrentOrdinaryGlow("requires shared UV0 and the emitted trilinear repeat or clamp sampler")
		}
	}
	if sh.Texturing.Textures[4].HasTransform {
		if _, _, err := currentSpatialUVRows(sh.Texturing.Textures[4]); err != nil {
			return -1, err
		}
	}
	if len(sh.Data.UVSets) == 0 || len(sh.Data.UVSets[0]) != len(sh.Positions) {
		return -1, unboundCurrentOrdinaryGlow("requires a complete shared UV0 stream")
	}
	for _, uv := range sh.Data.UVSets[0] {
		if !currentTextureFinite(float64(uv.X)) || !currentTextureFinite(float64(uv.Y)) {
			return -1, unboundCurrentOrdinaryGlow("nonfinite shared UV0")
		}
	}
	for _, normal := range sh.Data.Normals {
		if !currentTextureFinite(float64(normal.X)) || !currentTextureFinite(float64(normal.Y)) || !currentTextureFinite(float64(normal.Z)) {
			return -1, unboundCurrentOrdinaryGlow("nonfinite source NORMAL")
		}
	}
	for _, v := range []nap.NIFVec3{sh.Material.Ambient, sh.Material.Diffuse, sh.Material.Emissive, sh.Material.Specular} {
		if !currentTextureFinite(float64(v.X)) || !currentTextureFinite(float64(v.Y)) || !currentTextureFinite(float64(v.Z)) {
			return -1, unboundCurrentOrdinaryGlow("nonfinite material coefficient")
		}
	}
	if !currentTextureFinite(float64(sh.Material.Alpha)) {
		return -1, unboundCurrentOrdinaryGlow("nonfinite primary alpha")
	}
	if _, err := spatialBodyRaster(sh, false); err != nil {
		return -1, err
	}
	if _, _, err := spatialBlend(sh.Alpha); err != nil {
		return -1, err
	}
	return 0, nil
}

func currentGlowSpecularSource(sh *nap.RestShape, lighting OrdinaryLightingState) error {
	if len(sh.Data.VertexColors) != 0 && lighting.ColorVertex && lighting.SpecularMaterialSource == 1 &&
		(sh.Specular == nil || sh.Specular.Flags&1 != 0) {
		return unboundCurrentOrdinaryGlow("specular COLOR0 requires its secondary lighting program")
	}
	return nil
}

func currentOrdinaryGlowState(caps presentation.SourceDeviceCapabilities, lighting OrdinaryLightingState, projected bool) error {
	if err := caps.Validate(); err != nil {
		return unboundCurrentOrdinaryGlow(err.Error())
	}
	readers := uint32(2)
	if projected {
		readers++
	}
	if caps.MaxTextureBlendStages < readers || caps.MaxSimultaneousTextures < readers {
		return unboundCurrentOrdinaryGlow("source budgets require a separate GLOW pass and BASE alpha-tail")
	}
	if !lighting.Observed || lighting.SpecularMaterialSource > 2 {
		return unboundCurrentOrdinaryGlow("source material/color selectors are unobserved or unsupported")
	}
	if !lighting.DeviceFogObserved || lighting.DeviceFogEnabled {
		return unboundCurrentOrdinaryGlow("requires observed source device fog off")
	}
	return nil
}

func currentOrdinaryGlowEffects(environment *nap.CurrentEffectObservation, projected []*nap.CurrentEffectObservation) error {
	if environment != nil {
		if err := environment.Provenance().Admit(); err != nil {
			return err
		}
		state, err := environment.TextureEffect()
		if err != nil {
			return err
		}
		if state.Value.Enabled {
			return unboundCurrentOrdinaryGlow("active ENV requires its source GLOW membership")
		}
	}
	return admitOrdinaryProjectedEffects(projected)
}

func admitOrdinaryProjectedEffects(projected []*nap.CurrentEffectObservation) error {
	for _, effect := range projected {
		if effect == nil {
			return &nap.UnsupportedCurrent{Operation: "projected effect has no physical observation"}
		}
		if err := effect.Provenance().Admit(); err != nil {
			return err
		}

	}
	return nil
}

func prepareCurrentOrdinaryGlowTextures(pool *GeometryResidency, sh *nap.RestShape) (base, glow cachedTexture, err error) {
	for index, slot := range []int{0, 4} {
		source, known, sourceErr := sh.Texturing.Textures[slot].ObserveCurrentSourceTexture()
		if sourceErr != nil {
			return base, glow, sourceErr
		}
		if !known || source == nil {
			return base, glow, unboundCurrentOrdinaryGlow(fmt.Sprintf("Map%d lacks its non-NULL physical SourceTexture", slot))
		}
		texture, sourceErr := currentOrdinaryEnvironmentTexture(pool, source)
		if sourceErr != nil {
			return base, glow, sourceErr
		}
		if index == 0 {
			base = texture
		} else {
			glow = texture
		}
	}
	return base, glow, nil
}

func preparePacketGlowReaders(row *nap.CurrentRigidDrawObservation, sh *nap.RestShape, part *spatialPart) error {
	for _, slot := range []int{0, 4} {
		m := sh.Texturing.Textures[slot]
		if !m.HasTransform {
			continue
		}
		var input nap.CurrentOrdinaryBaseSamplerInput
		var ok bool
		if slot == 0 {
			input, ok = row.OrdinaryBaseSampler()
		} else {
			input, ok = row.OrdinaryGlowSampler()
		}
		if !ok {
			return unboundCurrentOrdinaryGlow(fmt.Sprintf("transformed Map%d has no captured sampler", slot))
		}
		sampler, err := currentObservedBaseSampler(input, m)
		if err != nil {
			return err
		}
		address := uint32(1)
		if m.Clamp == 0 {
			address = 3
		}
		if input.Min != 2 || input.Mag != 2 || input.Mip != 2 || input.AddressU != address || input.AddressV != address {
			return unboundCurrentOrdinaryGlow("animated reader lacks matching trilinear sampler state")
		}
		if _, _, err = currentSpatialUVRows(m); err != nil {
			return err
		}
		if slot == 0 {
			part.currentSampler = sampler
		} else {
			part.glowMapping = &spatialUV{slot: 4, retained: true}
		}
	}
	return nil
}

func (cache *shaderTextCache) currentOrdinaryGlowShader(sh *nap.RestShape, part *spatialPart, fw, fh int) (string, int, error) {
	return cache.currentGlowShader(sh, part, fw, fh, false)
}

func (cache *shaderTextCache) currentGlowShader(sh *nap.RestShape, part *spatialPart, fw, fh int, withoutEnvironment bool) (string, int, error) {
	slot, err := currentGlowSource(sh, withoutEnvironment)
	if err != nil {
		return "", slot, err
	}
	if part == nil || part.currentLight != nil || part.currentDecals != nil || part.currentEnvironment != nil || part.currentProgram != nil {
		return "", slot, errors.New("ordinary GLOW requires a fresh prepared primary material")
	}
	animated := sh.Texturing.Textures[4].HasTransform
	if animated != (part.glowMapping != nil) {
		return "", slot, unboundCurrentOrdinaryGlow("GLOW transform lacks its captured sampler")
	}
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return "", slot, err
	}
	code, _, err := spatialSurfaceShaderReaderSamplerInputs(sh, [3]float32{}, raster, spatialCurrentPrimary, true, slot, false, len(sh.Data.UVSets), true, part.observedBaseSampler())
	if err != nil {
		return "", slot, err
	}

	key := shaderTextKey{stage: glowPrimaryText, source: code, fw: fw, fh: fh}
	emissive := currentOrdinaryLightlessProgram(sh)
	if emissive {
		key.stage = glowEmissiveText
	}
	if sh.Alpha != nil {
		key.flags, key.threshold = sh.Alpha.Flags, sh.Alpha.Threshold
	}
	addition := currentGlowAddition
	if animated {
		addition = strings.Replace(addition, "glow_tex,UV", "glow_tex,glow_uv(UV)", 1)
	}
	code, err = cache.emit(key, func() (string, error) {
		var primary string
		if emissive {
			primary = emitCurrentEmissivePrimary(key.source, fw, fh, false)
		} else {
			primary = emitCurrentPrimaryShader(key.source, part, fw, fh)
		}
		return currentOrdinaryGlowOutput(primary, sh, addition)
	})
	if err != nil {
		return "", slot, err
	}
	part.mapping = &spatialUV{slot: slot, retained: true}
	if emissive {
		return code, slot, nil
	}
	part.normalSource = make([][3]float32, len(sh.Positions))
	for i, normal := range sh.Data.Normals {
		part.normalSource[i] = [3]float32{normal.X, normal.Y, normal.Z}
	}
	part.currentLight = &currentRigidLight{}
	if withoutEnvironment && !currentRigidSpecularQualified(sh) {
		if strings.Count(code, addition+"ALBEDO=display_rgb(ALBEDO);") != 1 || strings.Count(code, specularPrimaryVertex) != 1 || strings.Count(code, currentVertexLighting) != 1 {
			return "", slot, unboundCurrentSpecular("GLOW lost the primary vertex or completed RGB cascade")
		}
		code = withCurrentSecondaryCascade(code, addition)
		part.currentLight.specularProgram = true
	}
	return code, slot, nil
}

const currentGlowAddition = "vec3 glow_rgb=texture(glow_tex,UV).rgb;ALBEDO=clamp(ALBEDO+glow_rgb,vec3(0.),vec3(1.));"

func currentOrdinaryGlowOutput(code string, sh *nap.RestShape, addition string) (string, error) {
	mode, output, err := spatialBlend(sh.Alpha)
	if err != nil {
		return "", err
	}
	base := "uniform sampler2D albedo_tex:source_color,filter_linear_mipmap," + spatialSamplerWrap(sh.Texturing.Textures[0].Clamp) + ";"
	glow := "uniform sampler2D glow_tex:source_color,filter_linear_mipmap," + spatialSamplerWrap(sh.Texturing.Textures[4].Clamp) + ";"
	const primary = "ALBEDO=fog*v.rgb*current_primary0.rgb;"
	at := strings.Index(code, addition)
	if at < 0 || strings.Count(code, base) != 1 || strings.Count(code, glow) != 1 ||
		strings.Count(code, "uniform sampler2D albedo_tex:") != 1 || strings.Count(code, "uniform sampler2D glow_tex:") != 1 ||
		strings.Count(code, "texture(albedo_tex,") != 1 || strings.Count(code, "texture(glow_tex,") != 1 ||
		strings.Count(code, primary) != 1 || strings.Count(code, addition) != 1 ||
		strings.Index(code, primary) >= at || strings.Count(code, "void fragment()") != 1 ||
		strings.Count(code, "float alpha=v.a*current_primary0.a;") != 1 || strings.Contains(code, "current_split_fog") ||
		strings.Contains(code, "current_secondary0") || strings.Contains(code, "current_specular_enabled") ||
		strings.TrimSpace(code[at+len(addition):]) != output+"}" {
		return "", errors.New("ordinary GLOW output differs from its single BASE/Type1/GLOW cascade")
	}
	code = strings.Replace(code, base, strings.Replace(base, "source_color,", "", 1), 1)
	code = strings.Replace(code, glow, strings.Replace(glow, "source_color,", "", 1), 1)
	switch {
	case mode == "blend_mix":
		if strings.Contains(code, "display_rgb(") || strings.Count(code, "ALBEDO=") != 2 {
			return "", errors.New("ordinary GLOW MIX already has an output transfer")
		}
		code = strings.Replace(code, "void fragment()", spatialDisplayRGB+"void fragment()", 1)
		code = strings.Replace(code, addition, addition+"ALBEDO=display_rgb(ALBEDO);", 1)
	case spatialConvertsOutput(mode):
		if strings.Count(code, spatialDisplayRGB) != 1 || strings.Count(code, "ALBEDO=display_rgb(") != 1 ||
			strings.Count(code, "display_rgb(") != 2 || strings.Count(code, "ALBEDO=") != 3 {
			return "", errors.New("ordinary GLOW additive tail lost its one existing output transfer")
		}
	default:
		return "", errors.New("ordinary GLOW has an unqualified output mode")
	}
	return code, nil
}
