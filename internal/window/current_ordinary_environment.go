//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

func currentOrdinaryEnvironmentBackend(actual RendererIdentity) error {
	if actual.Backend != RendererCompatibility || actual.Method != "gl_compatibility" || actual.Driver != "opengl3" {
		return unboundCurrentEnvironment("typed ordinary BASE/ENV blend requires the actual GLES renderer; linear-target blend is unqualified")
	}
	return nil
}

func currentOrdinaryEnvironmentShape(sh *nap.RestShape, decals *currentDecalChain) (nap.NIFTextureDescriptorRaw, nap.NIFTextureDescriptorRaw, error) {
	return currentEnvironmentUV2Shape(sh, decals, false)
}

func rigidEnvironmentStreams(sh *nap.RestShape, part *spatialPart) currentEnvironmentUVStreams {
	if part != nil && part.currentDecals != nil && part.currentDecals.skin == nil &&
		sh != nil && sh.Texturing != nil && len(sh.Texturing.Textures) > 3 && !sh.Texturing.Textures[3].Enabled {
		return currentEnvironmentDecalUV0
	}
	return currentEnvironmentRigidUV2
}

func currentDecalEnvironmentBase(sh *nap.RestShape, chain *currentDecalChain) (nap.NIFTextureDescriptorRaw, error) {
	var zero nap.NIFTextureDescriptorRaw
	if err := currentOrdinaryDecalChainSource(sh, chain); err != nil {
		return zero, err
	}
	d := sh.Texturing.Textures
	if chain.skin != nil || sh.Raster.Vertex.Vertex != 0 || !d[6].Enabled || chain.passes[0].source == nil ||
		d[3].Enabled || sh.TextureFiles[3] != "" {
		return zero, unboundCurrentEnvironment("separate ENV without GLOSS requires an active rigid DECAL MIX")
	}
	if _, known, err := d[3].ObserveCurrentSourceTexture(); err != nil {
		return zero, err
	} else if known {
		return zero, unboundCurrentEnvironment("separate ENV cannot drop an established GLOSS slot")
	}
	return d[0], nil
}

func currentEnvironmentUV2Shape(sh *nap.RestShape, decals *currentDecalChain, plotSkin bool) (nap.NIFTextureDescriptorRaw, nap.NIFTextureDescriptorRaw, error) {
	var zero nap.NIFTextureDescriptorRaw
	if sh == nil {
		return zero, zero, unboundCurrentEnvironment("missing rigid ENV source")
	}
	mode, _, err := spatialBlend(sh.Alpha)
	if err != nil {
		return zero, zero, err
	}
	unblended := !plotSkin && (currentOpaqueAlpha(sh.Alpha) || currentTestOnlyAlpha(sh.Alpha))
	if !unblended && (sh.Alpha == nil || sh.Alpha.Flags&1 == 0 || mode != "blend_mix") {
		return zero, zero, unboundCurrentEnvironment("typed receiver requires unblended rigid BASE or source SRC_ALPHA/INV_SRC_ALPHA")
	}
	return currentEnvironmentUV2Readers(sh, decals, plotSkin)
}

func currentEnvironmentUV2Readers(sh *nap.RestShape, decals *currentDecalChain, plotSkin bool) (nap.NIFTextureDescriptorRaw, nap.NIFTextureDescriptorRaw, error) {
	var zero nap.NIFTextureDescriptorRaw
	if sh == nil || sh.Shader != "" || (sh.Bones != 0) != plotSkin || sh.Raster.Vertex == nil ||
		sh.Raster.Vertex.Vertex != 0 || sh.Raster.Vertex.Light != 1 || sh.Material == nil ||
		!currentRigidSpecularQualified(sh) || sh.Texturing == nil || sh.Texturing.ApplyMode != 2 ||
		len(sh.Texturing.Textures) <= 3 || len(sh.TextureFiles) <= 3 ||
		sh.TextureFiles[3] == "" {
		if sh != nil {
			return zero, zero, unboundCurrentEnvironment(fmt.Sprintf("typed receiver requires its rigid MCS0/LIGHT1 BASE/GLOSS program (shape %q id=%d shader=%q bones=%d vertex=%+v files=%q spec=%t)", sh.Name, sh.Object, sh.Shader, sh.Bones, sh.Raster.Vertex, sh.TextureFiles, currentRigidSpecularQualified(sh)))
		}
		return zero, zero, unboundCurrentEnvironment("typed receiver requires its rigid MCS0/LIGHT1 BASE/GLOSS program")
	}
	if err := currentMaterialBaseSource(sh, unboundCurrentEnvironment); err != nil {
		return zero, zero, err
	}
	if decals != nil {
		if err := currentOrdinaryDecalChainSource(sh, decals); err != nil {
			return zero, zero, err
		}
	}
	for index, descriptor := range sh.Texturing.Textures {
		if index != 0 && index != 3 && !(index == 6 && decals != nil) && descriptor.Enabled {
			return zero, zero, unboundCurrentEnvironment("typed BASE/GLOSS has another enabled material stage")
		}
	}
	for index, name := range sh.TextureFiles {
		if index != 0 && index != 3 && !(index == 6 && decals != nil) && name != "" {
			return zero, zero, unboundCurrentEnvironment("typed BASE/GLOSS has another authored material stage")
		}
	}
	base, gloss := sh.Texturing.Textures[0], sh.Texturing.Textures[3]
	for _, descriptor := range []nap.NIFTextureDescriptorRaw{base, gloss} {
		if err := validateEnvironmentMap(descriptor); err != nil {
			return zero, zero, err
		}
		if int(descriptor.UVSet) >= len(sh.Data.UVSets) || len(sh.Data.UVSets[descriptor.UVSet]) != len(sh.Positions) {
			return zero, zero, errors.New("typed ENV has invalid BASE/GLOSS UV topology")
		}
	}
	return base, gloss, nil
}

func validateEnvironmentMap(d nap.NIFTextureDescriptorRaw) error {
	if d.HasTransform {
		if _, _, err := uvRows(d.Transform); err != nil {
			return unboundCurrentEnvironment(err.Error())
		}
	}
	if !currentEnvironmentMapSampler(d) {
		return unboundCurrentEnvironment("typed BASE/GLOSS requires enabled Filter1/2, Clamp0/3")
	}
	return nil
}

func currentEnvironmentMapSampler(d nap.NIFTextureDescriptorRaw) bool {
	return d.Enabled && (d.Filter == 1 || d.Filter == 2) && (d.Clamp == 0 || d.Clamp == 3)
}

func currentEnvironmentPrimaryOutput(code string, alpha *nap.NIFAlphaPropertyRaw, decals *currentDecalChain) (string, error) {
	if decals != nil && decals.diffuseBase {
		return currentRetainedBaseOutputProfile(code, alpha, false, true)
	}
	if alpha != nil && alpha.Flags&1 == 0 {
		return currentRetainedBaseOutputProfile(code, alpha, true, decals != nil)
	}
	return currentOrdinaryEnvironmentBaseOutput(code, decals)
}

func currentOrdinaryEnvironmentBaseOutput(code string, decals *currentDecalChain) (string, error) {
	if decals != nil && (len(decals.passes) != 1 || decals.passes[0].slot != 6) {
		return "", unboundCurrentEnvironment("BASE split has no qualified single DECAL0 program")
	}
	if (decals == nil && strings.Contains(code, "current_split_fog")) ||
		(decals != nil && (strings.Count(code, "uniform bool current_split_fog=true;") != 1 ||
			strings.Count(code, "uniform bool current_split_fog") != 1)) {
		return "", unboundCurrentEnvironment("BASE split declaration differs from the admitted material")
	}
	const declaration = "uniform sampler2D albedo_tex:source_color,"
	const cascade = "ALBEDO=fog*v.rgb*current_primary0.rgb;"
	if strings.Count(code, declaration) != 1 || strings.Count(code, "uniform sampler2D albedo_tex:") != 1 ||
		strings.Count(code, "texture(albedo_tex,") != 1 || strings.Count(code, cascade) != 1 ||
		strings.Count(code, "void fragment()") != 1 || strings.Count(code, "ALBEDO=") != 1 ||
		strings.Count(code, "ALPHA=alpha;") != 1 || strings.Count(code, "ALPHA=") != 1 ||
		!strings.Contains(code, ",blend_mix;") || strings.Contains(code, "display_rgb(") {
		return "", unboundCurrentEnvironment("typed BASE MIX program differs from the reached literal cascade")
	}
	return editShaderText(code,
		shaderEdit{at: strings.Index(code, declaration), remove: len(declaration), text: "uniform sampler2D albedo_tex:"},
		insertAt(strings.Index(code, "void fragment()"), spatialDisplayRGB),
		insertAt(strings.Index(code, cascade)+len(cascade), "ALBEDO=display_rgb(ALBEDO);"),
	), nil
}

func currentOrdinaryAdditiveBaseOutputAlpha(code string, alpha *nap.NIFAlphaPropertyRaw) (string, error) {
	return currentAdditiveBaseOutputAlpha(code, alpha, spatialCurrentPrimary)
}

func currentAdditiveBaseOutputAlpha(code string, alpha *nap.NIFAlphaPropertyRaw, colors spatialColorSource) (string, error) {
	if !spatialWeighted(alpha) {
		return "", unboundCurrentEnvironment("typed weighted BASE requires its enabled source factors")
	}
	mode, tail, err := spatialBlend(alpha)
	if err != nil {
		return "", err
	}
	cut, discards := spatialAlphaCut(alpha), 0
	if cut != "" {
		discards = 1
	}
	const declaration = "uniform sampler2D albedo_tex:source_color,"
	var primaryAlpha, cascade string
	switch colors {
	case spatialCurrentPrimary:
		primaryAlpha = "float alpha=v.a*current_primary0.a;"
		cascade = "ALBEDO=fog*v.rgb*current_primary0.rgb;"
	case spatialCurrentUnlitVertex:
		primaryAlpha = "float alpha=v.a*source_color0.a;"
		cascade = "ALBEDO=fog*source_color0.rgb*v.rgb*vec3(1.0);"
	default:
		return "", unboundCurrentEnvironment("typed additive BASE has no admitted color operands")
	}

	fog := "vec3 fog=" + mapSpatialFogSample(0, 0) + ";"
	if strings.Count(code, declaration) != 1 || strings.Count(code, "uniform sampler2D albedo_tex:") != 1 ||
		strings.Count(code, "texture(albedo_tex,") != 1 || strings.Count(code, primaryAlpha+cut+" "+fog+cascade+" "+tail) != 1 ||
		strings.Count(code, primaryAlpha) != 1 || strings.Count(code, "vec3 fog=") != 1 ||
		strings.Count(code, "void fragment()") != 1 || strings.Count(code, "ALBEDO=") != 2 ||
		strings.Count(code, "ALPHA=") != 1 || strings.Count(code, spatialDisplayRGB) != 1 ||
		strings.Count(code, "display_rgb(") != 2 || !strings.Contains(code, ","+mode+";") ||
		strings.Count(code, "discard") != discards || strings.Contains(code, "current_split_fog") {
		return "", unboundCurrentEnvironment("typed weighted BASE program differs from the reached literal cascade")
	}
	return strings.Replace(code, declaration, "uniform sampler2D albedo_tex:", 1), nil
}

func currentOrdinaryEnvironmentTexture(pool *GeometryResidency, source *nap.CurrentSourceTextureObservation) (cachedTexture, error) {
	resident, err := pool.currentSourceTextureLease(source)
	if err != nil {
		return cachedTexture{}, err
	}
	return currentResidentSourceTextureValue(resident)
}

func currentResidentSourceTextureValue(resident *residentSourceTexture) (cachedTexture, error) {
	switch {
	case resident.errorTexture:

		if resident.rendererFormat != sourceTextureRendererBGR565 || resident.nativeFormat != godotSourceTextureRGB565 ||
			resident.levels != 1 || len(resident.extra) != 0 {
			return cachedTexture{}, unboundCurrentEnvironment("BGR565 borrow requires its actual one-level source error representation")
		}
	case resident.rendererFormat == sourceTextureRendererBGR565:
		if resident.nativeFormat != godotSourceTextureRGBA8 {
			return cachedTexture{}, unboundCurrentEnvironment("ordinary BGR565 borrow requires converted RGBA8")
		}
	case resident.rendererFormat <= sourceTextureRendererBGRA32,
		resident.rendererFormat >= sourceTextureRendererDXT1 && resident.rendererFormat <= sourceTextureRendererDXT5:
	default:

		return cachedTexture{}, unboundCurrentEnvironment("typed source representation is outside the direct color, DXT and error BGR565 transports")
	}
	info := SceneTexture{Path: resident.filename, ErrorTexture: resident.errorTexture, Width: resident.width,
		Height: resident.height, MipCount: resident.levels, SourceFaces: resident.sourceFaces}
	return resident.cachedUpload(info), nil
}

func prepareCurrentOrdinaryEnvironment(pool *GeometryResidency, actual RendererIdentity, sh *nap.RestShape,
	part *spatialPart, effect *nap.CurrentEffectObservation) (*currentEnvironmentPass, cachedTexture, error) {
	var empty cachedTexture
	if err := currentOrdinaryEnvironmentBackend(actual); err != nil {
		return nil, empty, err
	}
	return prepareCurrentOrdinaryEnvironmentSource(pool, sh, part, effect, spatialTargetBorrow{})
}

func (l *Land) prepareCurrentOrdinaryEnvironmentSrcAlphaADD(pool *GeometryResidency, sh *nap.RestShape,
	part *spatialPart, effect *nap.CurrentEffectObservation) (*currentEnvironmentPass, cachedTexture, error) {
	var w *Window
	if l != nil {
		w = l.window
	}
	return w.prepareCurrentOrdinaryEnvironmentSrcAlphaADD(pool, sh, part, effect, l.currentSourceDisplayEnvironmentTarget)
}

func (w *Window) prepareCurrentOrdinaryEnvironmentSrcAlphaADD(pool *GeometryResidency, sh *nap.RestShape,
	part *spatialPart, effect *nap.CurrentEffectObservation, targetBorrow func() (spatialTargetBorrow, error)) (*currentEnvironmentPass, cachedTexture, error) {
	return w.prepareCurrentOrdinaryEnvironmentSrcAlphaADDUV(pool, sh, part, effect, targetBorrow, rigidEnvironmentStreams(sh, part))
}

func (w *Window) prepareCurrentOrdinaryEnvironmentSrcAlphaADDUV(pool *GeometryResidency, sh *nap.RestShape,
	part *spatialPart, effect *nap.CurrentEffectObservation, targetBorrow func() (spatialTargetBorrow, error), streams currentEnvironmentUVStreams) (*currentEnvironmentPass, cachedTexture, error) {
	var empty cachedTexture
	if targetBorrow == nil {
		return nil, empty, unboundCurrentEnvironment("source-display ENV has no target reader")
	}
	target, err := targetBorrow()
	if err != nil {
		return nil, empty, err
	}
	if pool == nil || pool.w != w {
		return nil, empty, unboundCurrentEnvironment("source-display ENV physical pool belongs to another Window")
	}
	if part == nil || part.currentLight == nil {
		return nil, empty, unboundCurrentEnvironment("source-display ENV requires its existing rigid primary")
	}
	if _, _, err := currentSourceDisplayEnvironmentShapeUV(sh, part.currentDecals, part.currentLight.specularProgram, streams); err != nil {
		return nil, empty, err
	}
	return prepareCurrentEnvironmentSource(pool, sh, part, effect, target, streams)
}

func prepareCurrentOrdinaryEnvironmentSource(pool *GeometryResidency, sh *nap.RestShape,
	part *spatialPart, effect *nap.CurrentEffectObservation, target spatialTargetBorrow) (*currentEnvironmentPass, cachedTexture, error) {
	return prepareCurrentEnvironmentSource(pool, sh, part, effect, target, rigidEnvironmentStreams(sh, part))
}

func prepareCurrentEnvironmentSource(pool *GeometryResidency, sh *nap.RestShape,
	part *spatialPart, effect *nap.CurrentEffectObservation, target spatialTargetBorrow, streams currentEnvironmentUVStreams) (*currentEnvironmentPass, cachedTexture, error) {
	var empty cachedTexture
	if err := pool.check(); err != nil {
		return nil, empty, err
	}
	if part == nil || part.currentLight == nil {
		return nil, empty, unboundCurrentEnvironment("typed ENV requires its existing rigid primary")
	}
	if effect == nil || effect.Kind() != nap.DynamicTextureEffect {
		return nil, empty, unboundCurrentEnvironment("typed ENV has no actual TextureEffect observation")
	}
	if err := effect.Provenance().Admit(); err != nil {
		return nil, empty, err
	}
	value, err := effect.TextureEffect()
	if err != nil {
		return nil, empty, err
	}
	sampler := value.Value
	sourceOmitted := false
	if streams == currentEnvironmentSkinUV0 || streams == currentEnvironmentDecalUV0 {

		source, err := currentReachedTextureSource(value)
		if err != nil {
			return nil, empty, err
		}
		sourceOmitted = source == nil
		if source != nil {
			format, err := pool.CurrentSourceTextureFormat(source)
			if err != nil {
				return nil, empty, err
			}
			sourceOmitted = format == 0x16
		}
	}
	if !sourceOmitted && (sampler.Type != 2 || sampler.Generation != 2 || sampler.Clip ||
		sampler.Projection != ([9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}) || sampler.Translation != (nap.NIFVec3{})) {
		return nil, empty, unboundCurrentEnvironment("typed ENV requires the existing Type2/Generation2 projection")
	}
	var base, gloss nap.NIFTextureDescriptorRaw
	if streams == currentEnvironmentSkinUV0 {
		if part.currentLight.specularProgram {
			return nil, empty, unboundCurrentEnvironment("CPU Skin ENV admits no secondary program")
		}
		if err := currentSkinEnvironmentChainBinding(pool.w, sh, part.currentSkin, part.currentDecals); err != nil {
			return nil, empty, err
		}
		base, gloss = sh.Texturing.Textures[0], sh.Texturing.Textures[3]
	} else if streams == currentEnvironmentDecalUV0 {
		if part.currentLight.specularProgram {
			return nil, empty, unboundCurrentEnvironment("DECAL ENV admits no secondary program")
		}
		base, err = currentDecalEnvironmentBase(sh, part.currentDecals)
		if err != nil {
			return nil, empty, err
		}
	} else if streams != currentEnvironmentRigidUV2 {
		return nil, empty, unboundCurrentEnvironment("typed ENV has unknown physical UV readers")
	} else if part.currentLight.specularProgram {
		if part.currentDecals != nil {
			return nil, empty, unboundCurrentSpecular("separate ENV secondary does not admit DECAL")
		}
		if _, err := currentOrdinarySpecularEnvironmentSource(sh); err != nil {
			return nil, empty, err
		}
		base, gloss = sh.Texturing.Textures[0], sh.Texturing.Textures[3]
	} else {
		if target.domain {
			base, gloss, err = currentSourceDisplayEnvironmentShapeUV(sh, part.currentDecals, false, streams)
		} else {
			base, gloss, err = currentOrdinaryEnvironmentShape(sh, part.currentDecals)
		}
		if err != nil {
			return nil, empty, err
		}
	}
	baseSource, known, err := base.ObserveCurrentSourceTexture()
	if err != nil {
		return nil, empty, err
	}
	if !known || baseSource == nil {
		return nil, empty, unboundCurrentEnvironment("typed BASE has no established physical source")
	}
	baseTexture, err := currentOrdinaryEnvironmentTexture(pool, baseSource)
	if err != nil {
		return nil, empty, err
	}
	prepared := &currentEnvironmentPass{
		effect: effect, source: nap.CurrentEnvironment{Sampler: sampler},
		base: base, gloss: gloss, baseTexture: baseTexture,
		physical:            [3]*nap.CurrentSourceTextureObservation{baseSource, nil, value.SourceTexture},
		specularProgram:     part.currentLight.specularProgram,
		opaque:              part.currentLight.specularProgram || environmentOmitsBaseAlpha(sh.Alpha),
		sourceDisplayTarget: target,
		uvStreams:           streams, sourceOmitted: sourceOmitted,
	}

	if len(sh.TextureFiles) > 0 {
		prepared.baseName = sh.TextureFiles[0]
	}
	if len(sh.TextureFiles) > 3 {
		prepared.glossName = sh.TextureFiles[3]
	}

	if streams == currentEnvironmentRigidUV2 {
		set := gloss.UVSet
		part.auxUVSet = &set
		part.auxUV = make([][2]float32, len(sh.Positions))
		for i, uv := range sh.Data.UVSets[gloss.UVSet] {
			part.auxUV[i] = [2]float32{uv.X, uv.Y}
		}
	} else if part.auxUV != nil || part.auxUVSet != nil || part.auxLighting {
		return nil, empty, unboundCurrentEnvironment("ENV cannot replace its physical UV0 with an auxiliary stream")
	}
	if sourceOmitted || !sampler.Enabled {
		return prepared, baseTexture, nil
	}
	if !value.SourceTextureObserved {
		return nil, empty, unboundCurrentEnvironment("typed ENV source pointer is unobserved")
	}
	if value.SourceTexture == nil {
		return prepared, baseTexture, nil
	}
	if streams == currentEnvironmentSkinUV0 {
		if err := pool.w.currentSkinEnvironmentDevice(); err != nil {
			return nil, empty, err
		}
	}
	if sampler.Filter != 2 || (sampler.Clamp != 0 && sampler.Clamp != 3) {
		return nil, empty, unboundCurrentEnvironment("typed ENV requires existing Filter2 and Clamp0/3")
	}
	if streams != currentEnvironmentDecalUV0 {
		glossSource, known, err := gloss.ObserveCurrentSourceTexture()
		if err != nil {
			return nil, empty, err
		}
		if !known || glossSource == nil {
			return nil, empty, unboundCurrentEnvironment("typed GLOSS has no established physical source")
		}
		prepared.physical[1] = glossSource
		if prepared.glossTexture, err = currentOrdinaryEnvironmentTexture(pool, glossSource); err != nil {
			return nil, empty, err
		}
	}
	if prepared.environmentTexture, err = currentOrdinaryEnvironmentTexture(pool, value.SourceTexture); err != nil {
		return nil, empty, err
	}
	prepared.source.U, prepared.source.V, err = currentEnvironmentReflectionAxes(effect)
	if err != nil {
		return nil, empty, err
	}
	if target.profile.admitsEnvironmentADD() {
		prepared.sourceDisplay, err = pool.w.emitSourceDisplayEnvironmentChainUV(target, sh, base, gloss, sampler, baseTexture,
			prepared.glossTexture, prepared.environmentTexture, streams, part.currentDecals)
		prepared.code = prepared.sourceDisplay.code
	} else {
		prepared.code, err = pool.w.unitShaderCompiler().environmentProgram(sh, base, gloss, sampler, baseTexture,
			prepared.glossTexture, prepared.environmentTexture, prepared.specularProgram, streams)
	}
	if err != nil {
		return nil, empty, err
	}
	return prepared, baseTexture, nil
}

func currentEnvironmentReflectionAxes(effect *nap.CurrentEffectObservation) (u, v nap.NIFVec3, err error) {
	world, err := effect.World()
	if err != nil {
		return u, v, err
	}
	if err = lsystem.ValidateInstanceTransform(world); err != nil {
		return u, v, err
	}
	return nap.NIFVec3{X: world.Rotation[2], Y: world.Rotation[5], Z: world.Rotation[8]},
		nap.NIFVec3{X: -world.Rotation[1], Y: -world.Rotation[4], Z: -world.Rotation[7]}, nil
}

func sameMeshUV(a, b [2]float32) bool {
	return math.Float32bits(a[0]) == math.Float32bits(b[0]) &&
		math.Float32bits(a[1]) == math.Float32bits(b[1])
}

func sameMeshSourceUV(a, b nap.NIFVec2) bool {
	return sameMeshUV([2]float32{a.X, a.Y}, [2]float32{b.X, b.Y})
}

func currentOrdinaryEnvironmentUV(part, prepared *spatialPart) error {
	if prepared.currentEnvironment != nil && prepared.currentEnvironment.uvStreams == currentEnvironmentDecalUV0 {
		if part.currentEnvironment == nil || part.currentEnvironment.uvStreams != currentEnvironmentDecalUV0 ||
			part.currentDecals == nil || prepared.currentDecals == nil || part.auxUV != nil || part.auxUVSet != nil ||
			prepared.auxUV != nil || prepared.auxUVSet != nil || part.auxLighting {
			return unboundCurrentEnvironment("DECAL ENV changed its retained physical UV0 binding")
		}
		return nil
	}
	if prepared.currentEnvironment != nil && prepared.currentEnvironment.uvStreams == currentEnvironmentSkinUV0 {
		if part.currentEnvironment == nil || part.currentEnvironment.uvStreams != currentEnvironmentSkinUV0 ||
			part.currentSkin == nil || part.currentSkin != prepared.currentSkin ||
			part.auxUV != nil || part.auxUVSet != nil || prepared.auxUV != nil || prepared.auxUVSet != nil || part.auxLighting {
			return unboundCurrentEnvironment("CPU Skin ENV changed its retained physical UV0 binding")
		}
		return nil
	}
	if part.mesh != nil && (part.auxLighting || part.auxUVSet == nil || prepared.auxUVSet == nil ||
		*part.auxUVSet != *prepared.auxUVSet || !slices.EqualFunc(part.auxUV, prepared.auxUV, sameMeshUV)) {
		return unboundCurrentEnvironment("typed GLOSS UV changed beyond the retained mesh stream")
	}
	return nil
}

func sameCurrentEnvironmentSources(a, b [3]*nap.CurrentSourceTextureObservation) bool {
	for index := range a {
		if a[index] == nil || b[index] == nil {
			if a[index] != b[index] {
				return false
			}
		} else if !a[index].SameSource(b[index]) {
			return false
		}
	}
	return true
}

func (l *Land) publishCurrentOrdinaryEnvironment(sh *nap.RestShape, part *spatialPart, prepared *currentEnvironmentPass) error {
	return l.window.publishCurrentOrdinaryEnvironment(sh, part, prepared)
}

func (w *Window) publishCurrentOrdinaryEnvironment(sh *nap.RestShape, part *spatialPart, prepared *currentEnvironmentPass) error {
	pass := part.currentEnvironment
	if pass == nil || pass.effect == nil || prepared == nil {
		return unboundCurrentEnvironment("typed ENV has no retained physical pass record")
	}
	if pass.specularProgram != prepared.specularProgram || pass.opaque != prepared.opaque || pass.uvStreams != prepared.uvStreams || !pass.sameGlowProgram(prepared) {
		return unboundCurrentEnvironment("typed ENV changed its retained primary/secondary program")
	}
	if pass.sourceDisplayTarget != prepared.sourceDisplayTarget {
		return unboundCurrentEnvironment("typed ENV changed its retained target profile or borrow")
	}
	active := prepared.source.Sampler.Enabled && prepared.physical[2] != nil && !prepared.sourceOmitted
	if active && pass.material != nil && pass.sourceDisplay != prepared.sourceDisplay {
		return unboundCurrentEnvironment("typed ENV changed its retained emitted-program authority")
	}
	s := scene{w: w}
	same := pass.published && sameCurrentEnvironmentSources(pass.physical, prepared.physical) &&
		pass.baseTexture.ref == prepared.baseTexture.ref && pass.glossTexture.ref == prepared.glossTexture.ref &&
		pass.environmentTexture.ref == prepared.environmentTexture.ref && pass.sameGlowSource(prepared)
	wasPublished := pass.published
	pass.published = false
	if !same || part.currentBaseTexture != prepared.baseTexture.ref {
		if err := bindSpatialTexture(part, "albedo_tex", prepared.baseTexture); err != nil {
			return err
		}
		part.currentBaseTexture = prepared.baseTexture.ref
	}
	if !active {
		if pass.linked {
			if err := linkCurrentMaterialPasses(&s, part, false); err != nil {
				return err
			}
		}
		pass.effect, pass.source, pass.physical = prepared.effect, prepared.source, prepared.physical
		pass.baseTexture = prepared.baseTexture
		pass.sourceOmitted = prepared.sourceOmitted
		pass.published = true
		return nil
	}
	if pass.material == nil {
		pass.code = prepared.code

		pass.sourceDisplay = prepared.sourceDisplay
		pass.baseTexture, pass.glossTexture, pass.environmentTexture = prepared.baseTexture, prepared.glossTexture, prepared.environmentTexture

		part.currentLight.initialized = false
		if err := w.createCurrentEnvironment(sh, part); err != nil {
			return err
		}
		same, wasPublished = false, false
	}
	if !same {
		if err := prepared.bindTextures(part, pass.material); err != nil {
			return err
		}
	}
	if !pass.opaque {
		if err := updateSpatialReaderUV(&s, pass.material, &pass.baseMapping, prepared.base, "environment_base"); err != nil {
			return err
		}
	}
	if g := pass.glow; g != nil && g.material != nil {
		if err := updateSpatialReaderUV(&s, g.material, &g.baseMapping, prepared.base, "environment_base"); err != nil {
			return err
		}
	}
	if pass.uvStreams != currentEnvironmentDecalUV0 {
		if err := updateSpatialReaderUV(&s, pass.material, &pass.glossMapping, prepared.gloss, "environment_gloss"); err != nil {
			return err
		}
	}
	if !wasPublished || pass.source.U != prepared.source.U {
		s.set(pass.material, "set_shader_parameter", "environment_u", vec3{prepared.source.U.X, prepared.source.U.Y, prepared.source.U.Z})
	}
	if !wasPublished || pass.source.V != prepared.source.V {
		s.set(pass.material, "set_shader_parameter", "environment_v", vec3{prepared.source.V.X, prepared.source.V.Y, prepared.source.V.Z})
	}
	if !pass.linked {
		if err := linkCurrentMaterialPasses(&s, part, true); err != nil {
			return err
		}
	}
	if s.err != nil {
		return s.err
	}
	pass.effect, pass.source, pass.physical = prepared.effect, prepared.source, prepared.physical
	pass.base, pass.gloss = prepared.base, prepared.gloss
	pass.baseTexture, pass.glossTexture, pass.environmentTexture = prepared.baseTexture, prepared.glossTexture, prepared.environmentTexture
	pass.sourceDisplay = prepared.sourceDisplay
	pass.sourceOmitted = prepared.sourceOmitted
	if g := pass.glow; g != nil {
		g.texture, g.source = prepared.glow.texture, prepared.glow.source
	}
	pass.code, pass.linked, pass.published = prepared.code, true, true
	return nil
}
