//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"fmt"
	"strings"

	"bonasusx5/internal/nap"
)

type sourceDisplayEnvironmentEmission struct {
	code      string
	target    spatialTargetBorrow
	alpha     nap.NIFAlphaPropertyRaw
	uvStreams currentEnvironmentUVStreams
	type1     sourceDisplayType1MultiplyEmission
	clipped   bool
	glowOnly  bool
}

func (clip currentSourcePrimitiveClip) clipSkinEnvironment(pass *currentEnvironmentPass, target spatialTargetBorrow) error {
	if err := clip.validate(); err != nil {
		return err
	}
	if pass == nil || pass.uvStreams != currentEnvironmentSkinUV0 || pass.material != nil || pass.published || pass.linked ||
		pass.sourceDisplayTarget != target || !target.domain || target.profile != sourceDisplayMIXTypedADD {
		return unboundCurrentEnvironment("primitive clip lost its fresh Skin ENV target")
	}
	e := &pass.sourceDisplay
	if pass.sourceOmitted || !pass.source.Sampler.Enabled || pass.physical[2] == nil {
		if pass.code != "" || *e != (sourceDisplayEnvironmentEmission{}) {
			return unboundCurrentEnvironment("inactive clipped Skin ENV carries a program")
		}
		return nil
	}
	if e.clipped || e.code == "" || e.code != pass.code || e.target != target ||
		e.uvStreams != pass.uvStreams || e.type1.code != "" {
		return unboundCurrentEnvironment("primitive clip requires a matching Skin ENV emission")
	}
	e.clipped = true
	return nil
}

func currentSourceDisplayEnvironmentShape(sh *nap.RestShape, decals *currentDecalChain, specular bool) (nap.NIFTextureDescriptorRaw, nap.NIFTextureDescriptorRaw, error) {
	return currentSourceDisplayEnvironmentShapeUV(sh, decals, specular, currentEnvironmentRigidUV2)
}

func currentSourceDisplayEnvironmentShapeUV(sh *nap.RestShape, decals *currentDecalChain, specular bool, streams currentEnvironmentUVStreams) (nap.NIFTextureDescriptorRaw, nap.NIFTextureDescriptorRaw, error) {
	var zero nap.NIFTextureDescriptorRaw
	if specular {
		return zero, zero, unboundCurrentEnvironment("source-display ENV admits no specular pass")
	}
	if decals != nil {
		expected := currentEnvironmentRigidUV2
		if decals.skin != nil {
			expected = currentEnvironmentSkinUV0
		} else if streams == currentEnvironmentDecalUV0 {
			expected = currentEnvironmentDecalUV0
		}
		if streams != expected {
			return zero, zero, unboundCurrentEnvironment("ENV and DECAL geometry streams differ")
		}
		if _, err := currentSourceDisplayType1Prepared(sh, decals, decals.skin); err != nil {
			return zero, zero, err
		}
	}
	if sh == nil {
		return zero, zero, unboundCurrentEnvironment("source-display ENV has no source shape")
	}
	if streams == currentEnvironmentRigidUV2 && decals == nil && sourceDisplayOrdinaryOneOneCandidate(sh) {
		if _, err := sourceDisplayOrdinaryOneOneAlpha(sh.Alpha); err != nil {
			return zero, zero, err
		}
		return currentEnvironmentUV2Readers(sh, nil, false)
	}
	if (streams != currentEnvironmentRigidUV2 && streams != currentEnvironmentSkinUV0) || !currentOpaqueAlpha(sh.Alpha) {
		if _, err := sourceDisplayEnvironmentAlpha(sh.Alpha); err != nil {
			return zero, zero, err
		}
	}
	switch streams {
	case currentEnvironmentDecalUV0:
		base, err := currentDecalEnvironmentBase(sh, decals)
		return base, zero, err
	case currentEnvironmentRigidUV2:
		return currentOrdinaryEnvironmentShape(sh, decals)
	case currentEnvironmentPlotSkinUV2:
		if !currentDefaultMaterial(sh) || sh.SkinIssue != "" || sh.Coordinates != nap.ShapeWorldSpace ||
			len(sh.Positions) == 0 || len(sh.Normals) != len(sh.Positions) || sh.Specular == nil || sh.Specular.Flags&1 != 0 {
			return zero, zero, unboundCurrentEnvironment("Plot Skin requires completed deformed normals and specular off")
		}
		return currentEnvironmentUV2Shape(sh, nil, true)
	case currentEnvironmentSkinUV0:
		return currentSkinEnvironmentChainShape(sh, decals)
	default:
		return zero, zero, unboundCurrentEnvironment("source-display ENV has unknown physical UV readers")
	}
}

func sourceDisplayEnvironmentAlpha(alpha *nap.NIFAlphaPropertyRaw) (nap.NIFAlphaPropertyRaw, error) {
	if alpha == nil {
		return nap.NIFAlphaPropertyRaw{}, unboundCurrentEnvironment("source-display ENV has no source Alpha property")
	}
	const blend = uint16(1 | 6<<1 | 7<<5)

	flags := alpha.Flags &^ uint16(1<<13|7<<10|1<<9)
	if flags != blend && !currentTestOnlyAlpha(alpha) {
		return nap.NIFAlphaPropertyRaw{}, unboundCurrentEnvironment(fmt.Sprintf(
			"source-display ENV requires MIX or no blend, each with an optional alpha test, flags=0x%04x threshold=%d", alpha.Flags, alpha.Threshold))
	}
	return nap.NIFAlphaPropertyRaw{Flags: alpha.Flags, Threshold: alpha.Threshold}, nil
}

func (l *Land) currentSourceDisplayEnvironmentTarget() (spatialTargetBorrow, error) {
	var zero spatialTargetBorrow
	if l == nil || l.window == nil || l.units == nil || l.units.port == nil {
		return zero, unboundCurrentEnvironment("source-display ENV has no live Land target")
	}
	return l.window.currentSourceDisplayEnvironmentTargetFor(l.units.port, l.units.sourceDisplayProfile)
}

func (w *Window) currentSourceDisplayEnvironmentTargetFor(parent nodeRef, profile sourceDisplayTargetProfile) (spatialTargetBorrow, error) {
	var zero spatialTargetBorrow
	if w == nil || parent == nil {
		return zero, unboundCurrentEnvironment("source-display ENV has no live target")
	}
	target, err := w.borrowSpatialTarget(parent)
	if err != nil {
		return zero, err
	}
	if !target.profile.admitsEnvironmentADD() || profile != target.profile || !target.domain {
		return zero, unboundCurrentEnvironment("source-display ENV requires the explicit SRC_ALPHA/ONE target profile")
	}
	actual, err := w.RendererIdentity()
	if err != nil {
		return zero, err
	}
	if actual.Backend != RendererForwardPlus || actual.Method != "forward_plus" || actual.Driver != "vulkan" {
		return zero, unboundCurrentEnvironment("source-display ENV requires the actual Forward+ Vulkan renderer")
	}
	return target, nil
}

func (w *Window) emitSourceDisplayEnvironment(target spatialTargetBorrow, sh *nap.RestShape,
	baseDesc, glossDesc nap.NIFTextureDescriptorRaw, sampler nap.NIFTextureEffect,
	base, glossTexture, environmentTexture cachedTexture) (sourceDisplayEnvironmentEmission, error) {
	return w.emitSourceDisplayEnvironmentUV(target, sh, baseDesc, glossDesc, sampler, base, glossTexture, environmentTexture, currentEnvironmentRigidUV2)
}

func (w *Window) emitSourceDisplayEnvironmentUV(target spatialTargetBorrow, sh *nap.RestShape,
	baseDesc, glossDesc nap.NIFTextureDescriptorRaw, sampler nap.NIFTextureEffect,
	base, glossTexture, environmentTexture cachedTexture, streams currentEnvironmentUVStreams) (sourceDisplayEnvironmentEmission, error) {
	return w.emitSourceDisplayEnvironmentChainUV(target, sh, baseDesc, glossDesc, sampler, base, glossTexture, environmentTexture, streams, nil)
}

func (w *Window) emitSourceDisplayEnvironmentChainUV(target spatialTargetBorrow, sh *nap.RestShape,
	baseDesc, glossDesc nap.NIFTextureDescriptorRaw, sampler nap.NIFTextureEffect,
	base, glossTexture, environmentTexture cachedTexture, streams currentEnvironmentUVStreams, decals *currentDecalChain) (sourceDisplayEnvironmentEmission, error) {
	var zero sourceDisplayEnvironmentEmission
	if !target.profile.admitsEnvironmentADD() || !target.domain {
		return zero, unboundCurrentEnvironment("ENV emission requires the explicit SRC_ALPHA/ONE target borrow")
	}
	if _, err := target.resolve(w); err != nil {
		return zero, err
	}
	actual, err := w.RendererIdentity()
	if err != nil {
		return zero, err
	}
	if actual.Backend != RendererForwardPlus || actual.Method != "forward_plus" || actual.Driver != "vulkan" {
		return zero, unboundCurrentEnvironment("ENV emission requires the actual Forward+ Vulkan renderer")
	}
	selectedBase, selectedGloss, err := currentSourceDisplayEnvironmentShapeUV(sh, decals, false, streams)
	if err != nil {
		return zero, err
	}
	if baseDesc != selectedBase || glossDesc != selectedGloss {
		return zero, unboundCurrentEnvironment("ENV emission changed its validated BASE/GLOSS descriptors")
	}
	if !sampler.Enabled || sampler.Type != 2 || sampler.Generation != 2 || sampler.Clip ||
		sampler.Projection != ([9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}) || sampler.Translation != (nap.NIFVec3{}) ||
		sampler.Filter != 2 || (sampler.Clamp != 0 && sampler.Clamp != 3) ||
		base.ref == nil || (glossTexture.ref == nil) != (streams == currentEnvironmentDecalUV0) || environmentTexture.ref == nil {
		return zero, unboundCurrentEnvironment("ENV emission requires its active Type2/Generation2 physical BASE/GLOSS/ENV operands")
	}
	var type1 sourceDisplayType1MultiplyEmission
	if decals != nil {
		type1, err = currentSourceDisplayType1Prepared(sh, decals, decals.skin)
		if err != nil {
			return zero, err
		}
		if type1.target != target || decals.baseTexture.ref != base.ref {
			return zero, unboundCurrentEnvironment("combined ENV changed its Type1 target or physical BASE operand")
		}
	}

	code, err := w.unitShaderCompiler().environmentProgram(sh, baseDesc, glossDesc, sampler, base, glossTexture, environmentTexture, false, streams)
	if err != nil {
		return zero, err
	}
	alpha := nap.NIFAlphaPropertyRaw{Flags: sh.Alpha.Flags, Threshold: sh.Alpha.Threshold}
	if err := w.unitShaderCompiler().checkDisplayCoverage(streams.coverageStage(), code, alpha); err != nil {
		return zero, err
	}
	return sourceDisplayEnvironmentEmission{code: code, target: target, alpha: alpha, uvStreams: streams, type1: type1}, nil
}

func sourceDisplayEnvironmentCodePostcondition(code string, alpha nap.NIFAlphaPropertyRaw) error {
	return checkEnvironmentOutput(code, alpha, true)
}

func (streams currentEnvironmentUVStreams) coverageStage() shaderTextStage {
	if streams == currentEnvironmentDecalUV0 {
		return decalEnvironmentCoverageText
	}
	return environmentCoverageText
}

func checkEnvironmentOutput(code string, alpha nap.NIFAlphaPropertyRaw, gloss bool) error {
	return checkEnvironmentPassOutput(code, alpha, gloss, false)
}

func checkEnvironmentPassOutput(code string, alpha nap.NIFAlphaPropertyRaw, gloss, glowOnly bool) error {

	before, tail := "void fragment(){", "ALBEDO=display_rgb(ALBEDO);ALPHA=0.;"
	alphaReads, cuts := 0, 0
	if environmentOmitsBaseAlpha(&alpha) {
		if !gloss || strings.Contains(code, "albedo_tex") || strings.Contains(code, "environment_base") {
			return unboundCurrentEnvironment("alpha-independent ENV requires GLOSS without a BASE reader")
		}
	} else {

		one := gloss && !glowOnly && alpha.Flags&0x1ff == 1
		if one {
			if _, err := sourceDisplayOrdinaryOneOneAlpha(&alpha); err != nil {
				return err
			}
		} else if _, err := sourceDisplayEnvironmentAlpha(&alpha); err != nil {
			return err
		}
		cut := spatialAlphaCut(&alpha)
		before = ".a*current_primary0.a;" + cut
		if !one && !currentTestOnlyAlpha(&alpha) {
			tail = "ALBEDO=display_rgb(ALBEDO*alpha);ALPHA=0.;"
		}
		alphaReads, cuts = 1, strings.Count(cut, "discard")
	}
	operand := "*"
	if !gloss {
		if strings.Contains(code, "gloss_") {
			return unboundCurrentEnvironment("unmasked ENV acquired a GLOSS reader")
		}
		operand = ";"
	}
	ordered := strings.Count(code, before+"ALBEDO=texture(environment_tex,environment_uv).rgb"+operand) +
		strings.Count(code, before+"ALBEDO=environment_authored(environment_uv).rgb"+operand)
	if glowOnly {
		if gloss || strings.Contains(code, "environment_tex") || strings.Contains(code, "environment_uv") || currentOpaqueAlpha(&alpha) || currentTestOnlyAlpha(&alpha) {
			return unboundCurrentEnvironment("GLOW tail replaced the ENV or BASE alpha reader")
		}
		ordered = strings.Count(code, before+"ALBEDO=texture(glow_tex,UV).rgb;") + strings.Count(code, before+"ALBEDO=glow_authored(UV).rgb;")
	}
	if strings.Count(code, spatialDisplayRGB) != 1 || strings.Count(code, "display_rgb(") != 2 ||
		strings.Count(code, tail) != 1 || strings.Count(code, "void fragment()") != 1 ||
		strings.Count(code, "float alpha=") != alphaReads || strings.Count(code, ".a*current_primary0.a;") != alphaReads ||
		strings.Count(code, "ALBEDO=") != 2 || strings.Count(code, "ALPHA=") != 1 ||
		strings.Count(code, "blend_premul_alpha") != 1 || strings.Contains(code, "source_color") ||
		ordered != 1 || strings.Count(code, "discard") != cuts {
		return unboundCurrentEnvironment("source-display ENV changed its ordered alpha/ENV operations or single raw additive output")
	}
	return nil
}

func (e sourceDisplayEnvironmentEmission) materialCode(part *spatialPart, sh *nap.RestShape) (string, int, error) {
	if e.code == "" || part == nil || part.currentLight == nil {
		return "", 0, unboundCurrentEnvironment("missing closed ENV emission or material owner")
	}
	if _, _, err := currentSourceDisplayEnvironmentShapeUV(sh, part.currentDecals, part.currentLight != nil && part.currentLight.specularProgram, e.uvStreams); err != nil {
		return "", 0, err
	}
	if (part.currentDecals != nil) != (e.type1.code != "") {
		return "", 0, unboundCurrentEnvironment("ENV material changed its admitted DECAL/Type1 chain")
	}
	if e.type1.code != "" {
		companion, err := currentSourceDisplayType1Prepared(sh, part.currentDecals, part.currentDecals.skin)
		if err != nil {
			return "", 0, err
		}
		if companion != e.type1 || companion.target != e.target {
			return "", 0, unboundCurrentEnvironment("ENV material lost its closed same-target Type1 companion")
		}
	}
	if e.uvStreams == currentEnvironmentPlotSkinUV2 && (part.resident != nil || part.currentSkin != nil ||
		part.currentLight == nil || len(part.normalSource) != len(sh.Positions) || len(part.auxUV) != len(sh.Positions)) {
		return "", 0, unboundCurrentEnvironment("Plot Skin lost its mutable P/N/UV2 surface")
	}
	if e.uvStreams == currentEnvironmentSkinUV0 {
		if err := currentSkinEnvironmentChainBinding(e.target.owner, sh, part.currentSkin, part.currentDecals); err != nil {
			return "", 0, err
		}
		if !part.currentSkin.sameNative(part.mesh) {
			return "", 0, unboundCurrentEnvironment("CPU Skin ENV material changed its native surface owner")
		}
	}
	if sh.Alpha.Flags != e.alpha.Flags || sh.Alpha.Threshold != e.alpha.Threshold {
		return "", 0, unboundCurrentEnvironment("source-display ENV Alpha changed after closed emission")
	}
	code, priority := e.code, 0
	if part.bodyClass != 0 {
		code, priority = worldMaterialOrderMode(code, sh, part.bodyClass, part.deferAlpha)
	}
	code = part.retainedShader(code)
	return e.finishProgram(code, priority)
}

func (e sourceDisplayEnvironmentEmission) finishProgram(code string, priority int) (string, int, error) {

	if e.glowOnly {
		if e.clipped || e.uvStreams != currentEnvironmentSkinUV0 {
			return "", 0, unboundCurrentEnvironment("GLOW tail lost its CPU Skin target")
		}
		if err := checkEnvironmentPassOutput(code, e.alpha, false, true); err != nil {
			return "", 0, err
		}
	} else if err := e.target.owner.unitShaderCompiler().checkDisplayCoverage(e.uvStreams.coverageStage(), code, e.alpha); err != nil {
		return "", 0, err
	}
	if e.clipped {
		var err error
		code, err = currentSourceClipProgram(code)
		if err != nil {
			return "", 0, err
		}
	}
	return code, priority, nil
}
