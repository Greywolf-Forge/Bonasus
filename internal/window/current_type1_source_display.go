//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"strings"

	"bonasusx5/internal/nap"
)

type sourceDisplayType1MultiplyEmission struct {
	code    string
	target  spatialTargetBorrow
	clipped bool
	alpha   nap.NIFAlphaPropertyRaw
	base    nap.NIFTextureDescriptorRaw
}

func sourceDisplayType1BaseDescriptor(d nap.NIFTextureDescriptorRaw) nap.NIFTextureDescriptorRaw {
	return nap.NIFTextureDescriptorRaw{Enabled: d.Enabled, Filter: d.Filter, Clamp: d.Clamp, UVSet: d.UVSet}
}

func currentSourceDisplayType1Source(sh *nap.RestShape, chain *currentDecalChain) error {
	return currentSourceDisplayType1Geometry(sh, chain, nil)
}

func currentSourceDisplayType1Geometry(sh *nap.RestShape, chain *currentDecalChain, skin *currentOrdinarySkinSlot) error {
	if err := currentDefaultDecalChainSource(sh, chain, skin); err != nil {
		return err
	}
	if !currentOpaqueAlpha(sh.Alpha) {
		if _, err := sourceDisplayEnvironmentAlpha(sh.Alpha); err != nil {
			return err
		}
	}
	for _, slot := range []int{0, 6} {
		if slot == 0 && chain.diffuseBase {

			continue
		}
		source, known, err := sh.Texturing.Textures[slot].ObserveCurrentSourceTexture()
		if err != nil {
			return err
		}
		if !known || slot == 0 && source == nil {
			return unboundCurrentDecal("source-display Type1 requires observed Map0/Map6 and a non-NULL BASE")
		}
	}
	return nil
}

func currentSourceDisplayType1Operands(sh *nap.RestShape, chain *currentDecalChain, skin *currentOrdinarySkinSlot) error {
	if err := currentSourceDisplayType1Geometry(sh, chain, skin); err != nil {
		return err
	}
	base, _, err := sh.Texturing.Textures[0].ObserveCurrentSourceTexture()
	if err != nil {
		return err
	}
	matched := chain.baseSource != nil && chain.baseSource.SameSource(base) && chain.baseTexture.ref != nil
	if chain.diffuseBase {
		matched = chain.baseSource == nil && chain.baseTexture.ref == nil && base == nil
	}
	if !matched || chain.fog.texture.ref != chain.baseTexture.ref ||
		sourceDisplayType1BaseDescriptor(chain.base) != sourceDisplayType1BaseDescriptor(sh.Texturing.Textures[0]) {
		return unboundCurrentDecal("source-display Type1 lost its prepared physical BASE/alpha operand")
	}
	pass := &chain.passes[0]
	d := sh.Texturing.Textures[6]
	if d.Enabled {
		source, _, err := d.ObserveCurrentSourceTexture()
		if err != nil {
			return err
		}
		if source != nil && (pass.source == nil || !pass.source.SameSource(source) || pass.texture.ref == nil || pass.code == "") {
			return unboundCurrentDecal("source-display Type1 lost its active physical DECAL0 companion")
		}
	}
	return nil
}

func currentSourceDisplayType1Companion(sh *nap.RestShape, chain *currentDecalChain) (sourceDisplayType1MultiplyEmission, error) {
	return currentSourceDisplayType1Prepared(sh, chain, nil)
}

func currentSourceDisplayType1Prepared(sh *nap.RestShape, chain *currentDecalChain, skin *currentOrdinarySkinSlot) (sourceDisplayType1MultiplyEmission, error) {
	var zero sourceDisplayType1MultiplyEmission
	if err := currentSourceDisplayType1Operands(sh, chain, skin); err != nil {
		return zero, err
	}
	e := chain.fog.sourceDisplay
	if e.code == "" || e.code != chain.fog.code || !e.target.domain || e.target.profile != sourceDisplayMIXTypedADD ||
		e.base != sourceDisplayType1BaseDescriptor(sh.Texturing.Textures[0]) ||
		e.alpha.Flags != sh.Alpha.Flags || e.alpha.Threshold != sh.Alpha.Threshold {
		return zero, unboundCurrentDecal("combined source-display chain lacks its closed Type1/BASE/Alpha/target companion")
	}
	if err := e.target.owner.unitShaderCompiler().checkDisplayCoverage(chain.coverageStage(), e.code, e.alpha); err != nil {
		return zero, err
	}
	return e, nil
}

func (w *Window) emitSourceDisplayType1Multiply(target spatialTargetBorrow, sh *nap.RestShape,
	chain *currentDecalChain, skin *currentOrdinarySkinSlot, fw, fh int) (sourceDisplayType1MultiplyEmission, error) {
	var zero sourceDisplayType1MultiplyEmission
	if !target.domain || target.profile != sourceDisplayMIXTypedADD {
		return zero, unboundCurrentDecal("source-display Type1 requires the actual profile3/UNORM8 target")
	}
	if _, err := target.resolve(w); err != nil {
		return zero, err
	}
	actual, err := w.RendererIdentity()
	if err != nil {
		return zero, err
	}
	if actual.Backend != RendererForwardPlus || actual.Method != "forward_plus" || actual.Driver != "vulkan" {
		return zero, unboundCurrentDecal("source-display Type1 requires actual Forward+ Vulkan")
	}
	if err := currentSourceDisplayType1Operands(sh, chain, skin); err != nil {
		return zero, err
	}
	code, err := w.shaderText.decalFogProgram(sh, fw, fh)
	if err != nil {
		return zero, err
	}
	compiler := w.unitShaderCompiler()
	key := shaderTextKey{stage: type1DisplayText, source: code, filter: chain.base.Filter,
		extraLevels: len(chain.baseTexture.levels), mipCount: chain.baseTexture.mipCount}
	code, err = compiler.emit(key, func() (string, error) {
		if chain.diffuseBase {
			return code, nil
		}
		const declaration = "uniform sampler2D albedo_tex:source_color,"
		if strings.Count(code, declaration) != 1 {
			return "", unboundCurrentDecal("source-display Type1 changed its single BASE alpha reader")
		}
		raw := strings.Replace(code, declaration, "uniform sampler2D albedo_tex:", 1)
		return mipShader(raw, chain.baseTexture, int(chain.base.Filter)), nil
	})
	if err != nil {
		return zero, err
	}
	alpha := nap.NIFAlphaPropertyRaw{Flags: sh.Alpha.Flags, Threshold: sh.Alpha.Threshold}
	if err := compiler.checkDisplayCoverage(chain.coverageStage(), code, alpha); err != nil {
		return zero, err
	}
	return sourceDisplayType1MultiplyEmission{code: code, target: target, alpha: alpha,
		base: sourceDisplayType1BaseDescriptor(chain.base)}, nil
}

func (c *currentDecalChain) coverageStage() shaderTextStage {
	if c.diffuseBase {
		return diffuseType1CoverageText
	}
	return type1CoverageText
}

func sourceDisplayType1CodePostcondition(code string, alpha nap.NIFAlphaPropertyRaw) error {
	return checkType1Alpha(code, alpha, false)
}

func checkType1Alpha(code string, alpha nap.NIFAlphaPropertyRaw, diffuse bool) error {
	if !currentOpaqueAlpha(&alpha) {
		if _, err := sourceDisplayEnvironmentAlpha(&alpha); err != nil {
			return err
		}
	}
	cut := spatialAlphaCut(&alpha)
	operand := ".a*current_primary0.a;"
	if diffuse {
		if strings.Contains(code, "albedo_tex") {
			return unboundCurrentDecal("diffuse Type1 introduced a BASE sampler")
		}
		operand = "float alpha=current_primary0.a;"
	}
	ordered := operand + cut + "vec3 fog=" + mapSpatialFogSample(0, 0) +
		";ALBEDO=display_rgb(fog);ALPHA=1.0;"
	if strings.Count(code, spatialDisplayRGB) != 1 || strings.Count(code, "display_rgb(") != 2 ||
		strings.Count(code, ",blend_mul;") != 1 || strings.Count(code, "void fragment()") != 1 ||
		strings.Count(code, "float alpha=") != 1 || strings.Count(code, operand) != 1 ||
		strings.Count(code, "ALBEDO=") != 1 || strings.Count(code, "ALPHA=") != 1 ||
		strings.Count(code, ordered) != 1 || strings.Count(code, "discard") != strings.Count(cut, "discard") ||
		strings.Contains(code, "source_color") {
		return unboundCurrentDecal("source-display Type1 changed its ordered BASE alpha/cut, raw multiplier or coverage-preserving output")
	}
	return nil
}

func (e sourceDisplayType1MultiplyEmission) materialCode(part *spatialPart, sh *nap.RestShape) (string, int, error) {
	if part == nil || part.currentLight == nil || part.currentDecals == nil || part.currentLight.specularProgram != part.currentDecals.secondary {
		return "", 0, unboundCurrentDecal("typed Type1 lost the primary program of its DECAL chain")
	}
	if skin := part.currentSkin; skin != nil && !skin.sameNative(part.mesh) {
		return "", 0, unboundCurrentDecal("typed Type1 lost its completed Skin mesh")
	}
	companion, err := currentSourceDisplayType1Prepared(sh, part.currentDecals, part.currentSkin)
	if err != nil {
		return "", 0, err
	}
	if companion != e {
		return "", 0, unboundCurrentDecal("typed Type1 material changed its closed chain authority")
	}
	code, priority := e.code, 0
	if part.bodyClass != 0 {
		code, priority = worldMaterialOrderMode(code, sh, part.bodyClass, part.deferAlpha)
	}
	code = part.retainedShader(code)
	if err := e.target.owner.unitShaderCompiler().checkDisplayCoverage(part.currentDecals.coverageStage(), code, e.alpha); err != nil {
		return "", 0, err
	}

	if e.clipped {
		code, err = currentSourceClipProgram(code)
		if err != nil {
			return "", 0, err
		}
	}
	return code, priority, nil
}

func (clip currentSourcePrimitiveClip) clipUnitDecals(chain *currentDecalChain, target spatialTargetBorrow) error {
	if err := clip.validate(); err != nil {
		return err
	}
	if chain == nil || len(chain.passes) != 1 || chain.passes[0].slot != 6 || chain.published {
		return unboundCurrentDecal("primitive clip requires a fresh Unit DECAL0 chain")
	}
	tail := &chain.fog.sourceDisplay
	if tail.clipped || tail.code == "" || tail.code != chain.fog.code || tail.target != target ||
		!target.domain || target.profile != sourceDisplayMIXTypedADD {
		return unboundCurrentDecal("primitive clip lost its physical Type1 target")
	}
	pass := &chain.passes[0]
	if pass.source != nil {
		code, err := clip.program(pass.code)
		if err != nil {
			return err
		}
		pass.code = code
	} else if pass.code != "" {
		return unboundCurrentDecal("clipped DECAL0 program has no physical source")
	}
	tail.clipped = true
	return nil
}
