//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"strings"

	"bonasusx5/internal/nap"
)

type sourceDisplayOrdinaryOneOneEmission struct {
	code        string
	target      spatialTargetBorrow
	alpha       nap.NIFAlphaPropertyRaw
	slot        int
	source      int32
	texture     string
	filter      uint32
	clamp       uint32
	uv          uint32
	vertex      uint32
	raster      string
	clip        *currentSourcePrimitiveClip
	environment *currentEnvironmentPass
	scenePose   *nap.Pose
	tileDiffuse bool
	refractable bool
}

func sourceDisplayOrdinaryOneOneCandidate(sh *nap.RestShape) bool {
	return sh != nil && sh.Alpha != nil && sh.Alpha.Flags&1 != 0 &&
		sh.Alpha.Flags>>1&15 == 0 && sh.Alpha.Flags>>5&15 == 0
}

func sourceDisplayOrdinaryOneOneAlpha(alpha *nap.NIFAlphaPropertyRaw) (nap.NIFAlphaPropertyRaw, error) {

	if alpha != nil {
		flags := alpha.Flags &^ uint16(1<<13)

		if flags == 1|1<<9 || flags == 1|1<<9|4<<10 || flags&^uint16(7<<10) == 1 {
			return nap.NIFAlphaPropertyRaw{Flags: alpha.Flags, Threshold: alpha.Threshold}, nil
		}
	}
	return nap.NIFAlphaPropertyRaw{}, &refusedMaterial{nap.UnsupportedCurrent{Operation: "source-display ordinary BASE requires ONE/ONE with ALWAYS, GREATER or disabled Alpha test"}}
}

func sourceDisplayOrdinaryOneOneShape(sh *nap.RestShape) (nap.NIFTextureDescriptorRaw, nap.NIFAlphaPropertyRaw, error) {
	return ordinaryOneOneBinding(sh, nil)
}

func ordinaryOneOneBinding(sh *nap.RestShape, part *spatialPart) (nap.NIFTextureDescriptorRaw, nap.NIFAlphaPropertyRaw, error) {
	return poseOneOneBinding(sh, part, nil)
}

func poseOneOneBinding(sh *nap.RestShape, part *spatialPart, pose *nap.Pose) (nap.NIFTextureDescriptorRaw, nap.NIFAlphaPropertyRaw, error) {
	var zero nap.NIFTextureDescriptorRaw
	if pose != nil {
		if part == nil || part.currentSkin != nil || part.currentEnvironment != nil || part.currentSampler.observed ||
			sh == nil || sh.Bones != 0 && !pose.SuppliesSoftwareSkin(sh) {
			return zero, nap.NIFAlphaPropertyRaw{}, unboundCurrentUnitRigid("ONE/ONE requires a sampled scene geometry")
		}
	} else if part != nil && part.currentSkin != nil {
		if !currentUnitDefaultSkinGeometry(sh, part.currentSkin) {
			return zero, nap.NIFAlphaPropertyRaw{}, unboundCurrentUnitRigid("ONE/ONE requires a completed Unit skin")
		}
	} else if sh != nil && sh.Bones != 0 {
		return zero, nap.NIFAlphaPropertyRaw{}, unboundCurrentUnitRigid("ONE/ONE missing Unit skin")
	}
	if sh == nil || sh.Shader != "" || sh.SkinIssue != "" ||
		sh.Material == nil || sh.Raster.Vertex == nil || sh.Raster.Vertex.Light != 1 ||
		(sh.Raster.Vertex.Vertex != 0 && sh.Raster.Vertex.Vertex != 2) ||
		(sh.Texturing != nil && sh.Texturing.ApplyMode != 2) {
		return zero, nap.NIFAlphaPropertyRaw{}, &refusedMaterial{nap.UnsupportedCurrent{Operation: "source-display ordinary ONE/ONE requires its rigid LIGHT1/MCS0-or-2 MODULATE BASE"}}
	}
	alpha, err := sourceDisplayOrdinaryOneOneAlpha(sh.Alpha)
	if err != nil {
		return zero, alpha, err
	}
	if part != nil && part.currentEnvironment != nil {

		pass := part.currentEnvironment
		if part.currentSkin != nil || part.currentDecals != nil || pass.uvStreams != currentEnvironmentRigidUV2 ||
			pass.specularProgram || pass.glow != nil || pass.effect == nil || pass.physical[0] == nil ||
			!pass.sourceDisplayTarget.domain || pass.sourceDisplayTarget.profile != sourceDisplayMIXTypedADD {
			return zero, alpha, unboundCurrentEnvironment("ONE/ONE requires a rigid same-target BASE/GLOSS receiver")
		}
		base, gloss, err := currentSourceDisplayEnvironmentShape(sh, nil, false)
		if err != nil {
			return zero, alpha, err
		}
		if base != pass.base || gloss != pass.gloss {
			return zero, alpha, unboundCurrentEnvironment("ONE/ONE changed its ENV companion descriptors")
		}
		return base, alpha, nil
	}

	if ordinaryBaseSlot(sh) < 0 {
		if part != nil && (part.currentSkin != nil || part.currentSampler.observed) {
			return zero, alpha, unboundCurrentUnitRigid("ONE/ONE diffuse-only pass cannot borrow a skin or sampler")
		}
		if _, err := currentRigidBaseMap(sh, false, baseOnly); err != nil {
			return zero, alpha, err
		}
		return zero, alpha, nil
	}
	base := sh.Texturing.Textures[0]
	if len(sh.TextureFiles) == 0 || sh.TextureFiles[0] == "" || base.SourceTexture < 0 || base.Filter != 2 || base.Clamp != 3 ||
		int(base.UVSet) >= len(sh.Data.UVSets) {
		return zero, alpha, &refusedMaterial{nap.UnsupportedCurrent{Operation: "source-display ordinary ONE/ONE requires its actual Filter2/repeat BASE and UV stream"}}
	}

	for i, descriptor := range sh.Texturing.Textures {
		if i != 0 && descriptor.Enabled {
			return zero, alpha, &refusedMaterial{nap.UnsupportedCurrent{Operation: fmt.Sprintf("source-display ordinary ONE/ONE additional Map%d requires its own program", i)}}
		}
	}

	if _, err := spatialBodyRaster(sh, false); err != nil {
		return zero, alpha, err
	}
	return base, alpha, nil
}

func oneOneTexture(sh *nap.RestShape) string {
	if ordinaryBaseSlot(sh) < 0 {
		return ""
	}
	return sh.TextureFiles[0]
}

func sourceDisplayOrdinaryOneOneReceiver(part *spatialPart) error {
	if part == nil || part.currentProgram != nil || part.currentGenerated != nil ||
		part.currentParticle != nil ||
		part.currentDecals != nil || part.auxLighting ||
		part.currentLight != nil && part.currentLight.specularProgram {
		return &nap.UnsupportedCurrent{Operation: "source-display ordinary ONE/ONE has no single rigid BASE receiver"}
	}
	return nil
}

func sourceDisplayOrdinaryOneOneProgram(sh *nap.RestShape, part *spatialPart, fw, fh int) (string, int, error) {
	return sourceDisplayOrdinaryOneOneProgramUV(sh, part, fw, fh, false)
}

func sourceDisplayOrdinaryOneOneProgramUV(sh *nap.RestShape, part *spatialPart, fw, fh int, retainedUV bool) (string, int, error) {
	return (*shaderTextCache)(nil).sourceDisplayOrdinaryOneOneProgramInputs(sh, part, fw, fh, ordinaryOneOneReader(retainedUV), nil)
}

type oneOneReader uint8

const (
	oneOneSurface oneOneReader = iota
	oneOneRetained
	oneOneContour
	oneOneTileDiffuse
)

func ordinaryOneOneReader(retainedUV bool) oneOneReader {
	if retainedUV {
		return oneOneRetained
	}
	return oneOneSurface
}

func (cache *shaderTextCache) sourceDisplayOrdinaryOneOneProgramInputs(sh *nap.RestShape, part *spatialPart, fw, fh int, reader oneOneReader, immutable *currentRigidLightlessObservation) (string, int, error) {
	return cache.oneOneProgram(sh, part, fw, fh, oneOneSource{reader: reader, immutable: immutable})
}

type oneOneSource struct {
	reader    oneOneReader
	immutable *currentRigidLightlessObservation
	scenePose *nap.Pose
	sceneSun  bool
}

func (cache *shaderTextCache) oneOneProgram(sh *nap.RestShape, part *spatialPart, fw, fh int, src oneOneSource) (string, int, error) {
	reader, immutable := src.reader, src.immutable
	if _, _, err := poseOneOneBinding(sh, part, src.scenePose); err != nil {
		return "", 0, err
	}
	if err := sourceDisplayOrdinaryOneOneReceiver(part); err != nil {
		return "", 0, err
	}
	var code string
	var slot int
	var err error
	if part.currentSkin != nil && (immutable != nil || reader != oneOneRetained) {
		return "", 0, unboundCurrentUnitRigid("ONE/ONE Unit skin requires retained BASE")
	}
	if reader == oneOneTileDiffuse {
		if immutable != nil || src.sceneSun || part.currentEnvironment != nil || part.currentLight != nil ||
			part.currentSampler.observed || sh.Raster.Vertex.Vertex != 2 || ordinaryBaseSlot(sh) != 0 ||
			!currentRigidSpecularQualified(sh) || len(sh.Positions) == 0 {
			return "", 0, errors.New("additive tile requires one COLOR0 and BASE source")
		}
		code, slot, err = tileDiffuseShader(sh, part, spatialCurrentPrimary)
		if err == nil {
			code = emitMapSpatialMaterial(code, fw, fh, false, false, false,
				"varying vec4 current_primary0;", "current_primary0=CUSTOM3;", false)
		}
	} else if src.scenePose != nil {
		if reader != oneOneSurface || immutable != nil {
			return "", 0, errors.New("sampled ONE/ONE geometry mixed two material sources")
		}
		code, slot, err = sampledOneOneProgram(sh, part, fw, fh, src.sceneSun)
	} else if immutable != nil {
		code, slot, err = cache.immutableOrdinaryBaseShader(sh, part, fw, fh, part.observedBaseSampler(), currentOrdinaryEmission{empty: *immutable}, currentLight0ColorPolicy{})
	} else if reader == oneOneContour && ordinaryBaseSlot(sh) < 0 {
		return "", 0, unboundCurrentUnitRigid("ONE/ONE contour requires an authored Map0")
	} else if reader == oneOneContour {
		if _, _, err = currentSpatialUVRows(sh.Texturing.Textures[0]); err != nil {
			return "", 0, err
		}
		code, slot, err = currentRigidPrimaryShader(sh, part, fw, fh, true)
	} else if reader == oneOneRetained && part.currentSkin != nil {
		if part.currentSampler.observed {

			if _, err = currentUnitDefaultSource(sh, part.currentSkin); err == nil {
				slot, err = currentOrdinarySkinBaseMaterialSource(sh, true)
			}
			if err == nil {
				code, err = cache.currentOrdinaryBaseMaterialProgram(sh, part, fw, fh, slot)
			}
		} else {
			code, slot, err = cache.currentUnitDefaultShader(sh, part, part.currentSkin, fw, fh)
		}
	} else if reader == oneOneRetained {
		code, slot, err = cache.currentRetainedRigidBaseShader(sh, part, fw, fh)
	} else {
		code, slot, err = currentRigidShader(sh, part, fw, fh)
	}
	if err != nil {
		return "", 0, err
	}
	if slot != ordinaryBaseSlot(sh) {
		return "", 0, &nap.UnsupportedCurrent{Operation: "source-display ordinary ONE/ONE changed its selected BASE slot"}
	}
	if reader != oneOneRetained || immutable != nil {
		key := shaderTextKey{stage: oneOneOutputText, source: code, base: slot >= 0, flags: sh.Alpha.Flags, threshold: sh.Alpha.Threshold}
		code, err = cache.emit(key, func() (string, error) {
			return currentRetainedBaseOutput(key.source, sh.Alpha, key.base)
		})
		if err != nil {
			return "", 0, err
		}
	}
	if err = cache.checkDisplayCoverage(oneOneCoverageText, code, *sh.Alpha); err != nil {
		return "", 0, err
	}
	return code, slot, nil
}

func (l *Land) emitSourceDisplayOrdinaryOneOne(sh *nap.RestShape, part *spatialPart, fw, fh int) (sourceDisplayOrdinaryOneOneEmission, int, error) {
	var zero sourceDisplayOrdinaryOneOneEmission
	target, err := l.currentContourBaseTarget()
	if err != nil {
		return zero, 0, err
	}
	return emitSourceDisplayOrdinaryOneOneForTarget(target, sh, part, fw, fh, false)
}

func emitSourceDisplayOrdinaryOneOneForTarget(target spatialTargetBorrow, sh *nap.RestShape, part *spatialPart, fw, fh int, retainedUV bool) (sourceDisplayOrdinaryOneOneEmission, int, error) {
	return emitSourceDisplayOrdinaryOneOneInputs(target, sh, part, fw, fh, ordinaryOneOneReader(retainedUV), nil)
}

func emitSourceDisplayImmutableOneOneForTarget(target spatialTargetBorrow, sh *nap.RestShape, part *spatialPart, fw, fh int, lightless currentRigidLightlessObservation) (sourceDisplayOrdinaryOneOneEmission, int, error) {
	return emitSourceDisplayOrdinaryOneOneInputs(target, sh, part, fw, fh, oneOneRetained, &lightless)
}

func emitSourceDisplayOrdinaryOneOneInputs(target spatialTargetBorrow, sh *nap.RestShape, part *spatialPart, fw, fh int, reader oneOneReader, immutable *currentRigidLightlessObservation) (sourceDisplayOrdinaryOneOneEmission, int, error) {
	return oneOneSource{reader: reader, immutable: immutable}.emit(target, sh, part, fw, fh)
}

func (src oneOneSource) emit(target spatialTargetBorrow, sh *nap.RestShape, part *spatialPart, fw, fh int) (sourceDisplayOrdinaryOneOneEmission, int, error) {
	reader, immutable := src.reader, src.immutable
	var zero sourceDisplayOrdinaryOneOneEmission
	if part != nil && part.currentEnvironment != nil && (part.currentEnvironment.sourceDisplayTarget != target || reader != oneOneSurface || immutable != nil) {
		return zero, 0, unboundCurrentEnvironment("ONE/ONE BASE requires the same target and rigid ENV surface")
	}
	if !target.domain || target.profile != sourceDisplayMIXTypedADD {
		return zero, 0, errors.New("source-display ordinary ONE/ONE requires the actual Forward profile3 target")
	}
	base, alpha, err := poseOneOneBinding(sh, part, src.scenePose)
	if err != nil {
		return zero, 0, err
	}
	code, slot, err := target.owner.unitShaderCompiler().oneOneProgram(sh, part, fw, fh, src)
	if err != nil {
		return zero, 0, err
	}
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return zero, 0, err
	}
	return sourceDisplayOrdinaryOneOneEmission{
		code: code, target: target, alpha: alpha, slot: slot, source: base.SourceTexture, tileDiffuse: reader == oneOneTileDiffuse,
		texture: oneOneTexture(sh), filter: base.Filter, clamp: base.Clamp,
		uv: base.UVSet, vertex: sh.Raster.Vertex.Vertex, raster: raster, environment: part.currentEnvironment, scenePose: src.scenePose,
	}, slot, nil
}

func (e sourceDisplayOrdinaryOneOneEmission) finalizeSource(sh *nap.RestShape, part *spatialPart, tex cachedTexture, clip *currentSourcePrimitiveClip) (sourceDisplayOrdinaryOneOneEmission, error) {
	var zero sourceDisplayOrdinaryOneOneEmission
	if e.clip != nil || e.code == "" {
		return zero, errors.New("ordinary ONE/ONE emission is absent or already clipped")
	}
	if err := sourceDisplayOrdinaryOneOneReceiver(part); err != nil {
		return zero, err
	}
	base, alpha, err := poseOneOneBinding(sh, part, e.scenePose)
	if err != nil {
		return zero, err
	}
	if alpha != e.alpha || ordinaryBaseSlot(sh) != e.slot || base.SourceTexture != e.source || oneOneTexture(sh) != e.texture ||
		base.Filter != e.filter || base.Clamp != e.clamp || base.UVSet != e.uv {
		return zero, errors.New("ordinary ONE/ONE finalization changed its source operands")
	}
	compiler := e.target.owner.unitShaderCompiler()
	if err = compiler.checkDisplayCoverage(oneOneCoverageText, e.code, e.alpha); err != nil {
		return zero, err
	}
	if e.slot >= 0 {
		e.code, err = part.spatialBaseMipShader(e.code, tex, &base)
		if err != nil {
			return zero, err
		}
	} else if tex.ref != nil || tex.mipCount != 0 {
		return zero, errors.New("ordinary ONE/ONE diffuse-only pass acquired a texture")
	}
	if clip != nil {
		e.code, err = compiler.clipProgram(*clip, e.code)
		if err != nil {
			return zero, err
		}
		value := *clip
		e.clip = &value
	}
	if err = e.codePostcondition(e.code, "void vertex(){"); err != nil {
		return zero, err
	}
	return e, nil
}

func (e sourceDisplayOrdinaryOneOneEmission) codePostcondition(code, position string) error {
	compiler := e.target.owner.unitShaderCompiler()
	if e.refractable {
		if !e.tileDiffuse || e.clip != nil {
			return errors.New("additive tile mixed projection owners")
		}
		var err error
		code, err = waterHalfBaseProgram(code, position)
		if err != nil {
			return err
		}
	}
	if e.tileDiffuse && strings.Count(code, "current_primary0=CUSTOM3;") != 1 {
		return errors.New("additive tile lost its diffuse vertex stream")
	}
	if e.clip != nil {
		var err error
		code, err = compiler.unclippedProgram(*e.clip, code, position)
		if err != nil {
			return err
		}
	}
	return compiler.checkDisplayCoverage(oneOneCoverageText, code, e.alpha)
}

func sourceDisplayOrdinaryOneOneCodePostcondition(code string, alpha *nap.NIFAlphaPropertyRaw) error {
	if _, err := sourceDisplayOrdinaryOneOneAlpha(alpha); err != nil {
		return err
	}
	primary := "float alpha=v.a*current_primary0.a;"
	cut := spatialAlphaCut(alpha)
	discards := 0
	if cut != "" {
		discards = 1
	}
	fog := "vec3 fog=" + mapSpatialFogSample(0, 0) + ";"
	cascade := "ALBEDO=fog*v.rgb*current_primary0.rgb;"
	tail := "ALBEDO=display_rgb(ALBEDO);ALPHA=0.;"
	if strings.Count(code, primary+cut+" "+fog+cascade+" "+tail) != 1 ||
		strings.Count(code, primary) != 1 || (cut != "" && strings.Count(code, cut) != 1) ||
		strings.Count(code, "discard") != discards || strings.Count(code, "void fragment()") != 1 ||
		strings.Count(code, "ALBEDO=") != 2 || strings.Count(code, "ALPHA=") != 1 ||
		strings.Count(code, spatialDisplayRGB) != 1 || strings.Count(code, "display_rgb(") != 2 ||
		strings.Count(code, "blend_premul_alpha") != 1 ||
		strings.Contains(code, ":source_color") || strings.Contains(code, "current_split_fog") {
		return &nap.UnsupportedCurrent{Operation: "source-display ordinary ONE/ONE changed its raw BASE/primary/FoW, Alpha test or alpha-independent output"}
	}
	return nil
}

func (e sourceDisplayOrdinaryOneOneEmission) admit(w *Window, target spatialTargetBorrow, sh *nap.RestShape, part *spatialPart, code string, slot int) error {
	if e.code == "" || code != e.code || target != e.target || !target.domain ||
		target.profile != sourceDisplayMIXTypedADD || slot != e.slot {
		return errors.New("ordinary ONE/ONE material lost its closed emission or exact target")
	}
	if _, err := target.resolve(w); err != nil {
		return err
	}
	if err := sourceDisplayOrdinaryOneOneReceiver(part); err != nil {
		return err
	}
	base, alpha, err := poseOneOneBinding(sh, part, e.scenePose)
	if err != nil {
		return err
	}
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return err
	}
	if e.environment != part.currentEnvironment || (e.environment != nil && e.environment.sourceDisplayTarget != target) {
		return errors.New("ordinary ONE/ONE lost its same-target ENV companion")
	}
	primary := part.currentLight != nil && part.currentLight.vertexDiffuse == (e.vertex == 2)
	if e.tileDiffuse {
		primary = e.vertex == 2 && part.currentLight == nil && part.mapping != nil && part.mapping.retained &&
			part.mapping.slot == 0 && len(part.colors) == len(sh.Positions) && len(part.colors) > 0
	}
	if alpha.Flags != e.alpha.Flags || alpha.Threshold != e.alpha.Threshold ||
		ordinaryBaseSlot(sh) != e.slot || base.SourceTexture != e.source || oneOneTexture(sh) != e.texture ||
		base.Filter != e.filter || base.Clamp != e.clamp || base.UVSet != e.uv ||
		sh.Raster.Vertex.Vertex != e.vertex || raster != e.raster ||
		!primary {
		return errors.New("ordinary ONE/ONE material changed its emitted source, Alpha, raster or primary")
	}
	return e.codePostcondition(code, "void vertex(){")
}
