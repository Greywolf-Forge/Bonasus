//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"strings"

	"bonasusx5/internal/nap"
)

func currentOrdinaryDecalSource(sh *nap.RestShape) error {
	return currentDefaultDecalSource(sh, nil)
}

func currentDefaultDecalSource(sh *nap.RestShape, skin *currentOrdinarySkinSlot) error {
	return currentSelectedDecalSource(sh, skin, false)
}

func currentSelectedDecalSource(sh *nap.RestShape, skin *currentOrdinarySkinSlot, secondary bool) error {
	if secondary {
		if err := currentSpecularMaterial(sh, false); err != nil {
			return err
		}
		if skin != nil || !currentDefaultMaterial(sh) || !hasSpatialMap(sh, 6) || hasSpatialMap(sh, 3) {
			return unboundCurrentSpecular("DECAL requires rigid default BASE/DECAL0 without ENV/GLOSS")
		}
	}
	geometry := sh != nil && sh.Bones == 0
	if skin != nil {
		geometry = currentUnitDefaultSkinGeometry(sh, skin) &&
			skin.layout.UVCount != 0 &&
			len(skin.uv) == skin.layout.VertexCount &&
			(skin.layout.UVCount < 2 || len(skin.auxUV) == skin.layout.VertexCount)
	}
	vertexColor := geometry && skin == nil && sh.Raster.Vertex != nil && sh.Raster.Vertex.Vertex == 2 &&
		len(sh.Positions) > 0 && len(sh.Data.VertexColors) == len(sh.Positions)
	if !geometry || sh.Shader != "" || sh.SkinIssue != "" ||
		sh.Raster.Vertex == nil || (sh.Raster.Vertex.Vertex != 0 && !vertexColor) || sh.Raster.Vertex.Light != 1 ||
		sh.Material == nil || (!secondary && !currentRigidSpecularQualified(sh)) || sh.Texturing == nil ||
		sh.Texturing.ApplyMode != 2 || len(sh.Texturing.Textures) <= 6 ||
		len(sh.TextureFiles) <= 6 {
		return unboundCurrentDecal("typed reader requires qualified primary LIGHT1 MODULATE BASE and DECAL0")
	}
	base, decal := sh.Texturing.Textures[0], sh.Texturing.Textures[6]
	if base.Enabled {
		if err := currentMaterialBaseSource(sh, unboundCurrentDecal); err != nil {
			return err
		}
	} else {
		_, known, err := base.ObserveCurrentSourceTexture()
		if err != nil {
			return err
		}
		if known || sh.TextureFiles[0] != "" || base.HasTransform || !decal.Enabled || secondary {
			return unboundCurrentDecal("diffuse primary requires a NULL Map0 and an active DECAL0")
		}
	}
	_, known, err := sh.Texturing.Textures[6].ObserveCurrentSourceTexture()
	if err != nil {
		return err
	}
	if sh.TextureFiles[6] == "" && !known {
		return unboundCurrentDecal("nameless DECAL0 has no established physical Map")
	}
	mode, _, err := spatialBlend(sh.Alpha)
	if err != nil {
		return err
	}

	if sh.Alpha == nil || mode != "blend_mix" {
		return unboundCurrentDecal("typed reader requires observed opaque or MIX BASE")
	}
	glow := skin != nil && currentSkinGlowReader(sh)
	for index, descriptor := range sh.Texturing.Textures {
		if index == 0 || index == 3 || index == 6 || (glow && index == 4) {
			continue
		}
		_, known, err := descriptor.ObserveCurrentSourceTexture()
		if err != nil {
			return err
		}
		if descriptor.Enabled || known {
			return unboundCurrentDecal("typed reader reached another established material stage")
		}
	}
	for index, name := range sh.TextureFiles {
		if index != 0 && index != 3 && index != 6 && (index != 4 || !glow) && name != "" {
			return unboundCurrentDecal("typed reader reached another authored material stage")
		}
	}

	if base.Enabled {
		if _, err := spatialFilter(base.Filter); err != nil || base.Clamp > 3 {
			return unboundCurrentDecal("typed BASE lost its sampler translation")
		}
	}
	if _, err := spatialFilter(decal.Filter); err != nil || decal.Clamp > 3 {
		return unboundCurrentDecal("typed DECAL0 lost its sampler translation")
	}
	for _, slot := range []int{0, 6} {
		if slot == 0 && !base.Enabled {
			continue
		}
		d := sh.Texturing.Textures[slot]
		uv := d.UVSet == 0 || (slot == 6 && d.UVSet == 1 && (skin == nil || skin.layout.UVCount >= 2))
		if !uv {
			return unboundCurrentDecal("typed BASE/DECAL0 requires its retained native UV")
		}
		if int(d.UVSet) >= len(sh.Data.UVSets) || len(sh.Data.UVSets[d.UVSet]) != len(sh.Positions) {
			return unboundCurrentDecal("typed BASE/DECAL0 lost its retained source UV")
		}
		if _, _, err := nap.TextureTransformRows(spatialUVTransform(d)); err != nil {
			return err
		}
	}
	if sh.TextureFiles[3] != "" && sh.Texturing.Textures[3].UVSet != 0 {
		return unboundCurrentDecal("combined GLOSS must use the same retained UV0")
	}
	return nil
}

func currentOrdinaryDecalChainSource(sh *nap.RestShape, chain *currentDecalChain) error {
	return currentDefaultDecalChainSource(sh, chain, nil)
}

func currentDefaultDecalChainSource(sh *nap.RestShape, chain *currentDecalChain, skin *currentOrdinarySkinSlot) error {
	if chain == nil || len(chain.passes) != 1 || chain.passes[0].slot != 6 {
		return unboundCurrentDecal("typed receiver has no single actual DECAL0 program")
	}
	if err := currentSelectedDecalSource(sh, skin, chain.secondary); err != nil {
		return err
	}
	if chain.diffuseBase == sh.Texturing.Textures[0].Enabled {
		return unboundCurrentDecal("primary selection differs from the physical Map0")
	}
	return nil
}

func currentOrdinaryDecalProgram(sh *nap.RestShape, part *spatialPart) (*nap.RestShape, error) {
	return currentDefaultDecalProgram(sh, part, nil)
}

func currentOrdinaryRigidProgram(sh *nap.RestShape, part *spatialPart, fw, fh int) (string, int, error) {
	view, err := currentOrdinaryDecalProgram(sh, part)
	if err != nil {
		return "", 0, err
	}
	var reader *currentRigidSurfaceReader
	if part.currentDecals != nil {

		reader = &currentRigidSurfaceReader{slot: part.currentDecals.baseSlot()}
	}
	return currentRigidShaderWithReader(view, part, fw, fh, reader)
}

func (cache *shaderTextCache) selectRetainedDecal(sh *nap.RestShape, part *spatialPart, skin *currentOrdinarySkinSlot, fw, fh int) (string, int, error) {
	if part == nil || part.currentDecals != nil || part.currentEnvironment != nil {
		return "", -1, unboundCurrentDecal("retained DECAL requires a fresh material")
	}
	if _, err := currentDefaultDecalProgram(sh, part, skin); err != nil {
		return "", -1, err
	}
	if part.currentDecals == nil {
		return "", -1, nil
	}

	if skin != nil {
		part.currentSkin, part.normalSource = skin, skin.normalInput
	}
	return cache.emitDefaultPrimary(sh, part, fw, fh, skin != nil)
}

func currentDefaultDecalPresent(sh *nap.RestShape) (bool, error) {
	if sh == nil || sh.Texturing == nil {
		return false, nil
	}
	present := len(sh.TextureFiles) > 6 && sh.TextureFiles[6] != ""
	if len(sh.Texturing.Textures) > 6 {
		_, known, err := sh.Texturing.Textures[6].ObserveCurrentSourceTexture()
		if err != nil {
			return false, err
		}
		present = present || sh.Texturing.Textures[6].Enabled || known
	}
	return present, nil
}

func currentDefaultDecalProgram(sh *nap.RestShape, part *spatialPart, skin *currentOrdinarySkinSlot) (*nap.RestShape, error) {
	return currentSelectedDecalProgram(sh, part, skin, false)
}

func currentSelectedDecalProgram(sh *nap.RestShape, part *spatialPart, skin *currentOrdinarySkinSlot, secondary bool) (*nap.RestShape, error) {
	present, err := currentDefaultDecalPresent(sh)
	if err != nil {
		return nil, err
	}
	if !present {
		return sh, nil
	}
	if err := currentSelectedDecalSource(sh, skin, secondary); err != nil {
		return nil, err
	}
	if part == nil {
		return nil, unboundCurrentDecal("typed program has no prepared material receiver")
	}
	part.currentDecals = &currentDecalChain{
		secondary: secondary, skin: skin,
		diffuseBase: !sh.Texturing.Textures[0].Enabled,
		base:        sh.Texturing.Textures[0], baseName: sh.TextureFiles[0],
		passes: []currentDecalPass{{slot: 6, descriptor: sh.Texturing.Textures[6], name: sh.TextureFiles[6]}},
	}
	return sh, nil
}

func currentOrdinaryDecalOutput(code string) (string, error) {
	const declaration = "uniform sampler2D albedo_tex:source_color,"
	const cascade = "ALBEDO=v.rgb*current_primary0.rgb;"
	if strings.Count(code, declaration) != 1 || strings.Count(code, "sampler2D albedo_tex") != 1 ||
		strings.Count(code, "texture(albedo_tex,") != 1 || strings.Count(code, cascade) != 1 ||
		strings.Count(code, "void fragment()") != 1 || strings.Count(code, "ALBEDO=") != 1 ||
		strings.Count(code, "ALPHA=alpha;") != 1 || strings.Count(code, "ALPHA=") != 1 ||
		!strings.Contains(code, "float alpha=v.a*current_primary0.a;") ||
		!strings.Contains(code, ",blend_mix;") || strings.Contains(code, "display_rgb(") ||
		strings.Contains(code, "map_fog") {
		return "", unboundCurrentDecal("typed DECAL MIX differs from the literal texture/primary program")
	}
	code = strings.Replace(code, declaration, "uniform sampler2D albedo_tex:", 1)
	code = strings.Replace(code, "void fragment()", spatialDisplayRGB+"void fragment()", 1)
	return strings.Replace(code, cascade, cascade+"ALBEDO=display_rgb(ALBEDO);", 1), nil
}

func currentOrdinaryDecalShader(sh *nap.RestShape, pass *currentDecalPass, coordinate string) (string, error) {
	return (*shaderTextCache)(nil).currentOrdinaryDecalShader(sh, pass, coordinate)
}

func (cache *shaderTextCache) currentOrdinaryDecalShader(sh *nap.RestShape, pass *currentDecalPass, coordinate string) (string, error) {
	return cache.ordinaryDecalSamplerShader(sh, pass, coordinate, nil)
}

func (cache *shaderTextCache) ordinaryDecalSamplerShader(sh *nap.RestShape, pass *currentDecalPass, coordinate string, sampler *CurrentOrdinarySampler) (string, error) {
	code, err := cache.decalSamplerProgram(sh, pass, coordinate, sampler)
	if err != nil {
		return "", err
	}
	code, err = cache.emit(shaderTextKey{stage: decalDisplayText, source: code}, func() (string, error) { return currentOrdinaryDecalOutput(code) })
	if err != nil {
		return "", err
	}
	if sampler != nil {
		return currentOrdinaryMipShader(code, pass.texture, *sampler)
	}
	return mipShader(code, pass.texture, int(pass.descriptor.Filter)), nil
}

func prepareCurrentOrdinaryDecals(pool *GeometryResidency, actual RendererIdentity, sh *nap.RestShape,
	part *spatialPart, fw, fh int) (*currentDecalChain, cachedTexture, error) {
	return prepareCurrentDefaultDecals(pool, actual, sh, part, nil, fw, fh)
}

func prepareCurrentDefaultDecals(pool *GeometryResidency, actual RendererIdentity, sh *nap.RestShape,
	part *spatialPart, skin *currentOrdinarySkinSlot, fw, fh int) (*currentDecalChain, cachedTexture, error) {
	var empty cachedTexture
	if err := currentOrdinaryEnvironmentBackend(actual); err != nil {
		return nil, empty, err
	}
	return prepareCurrentDefaultDecalsSource(pool, sh, part, skin, fw, fh, spatialTargetBorrow{})
}

func (w *Window) prepareCurrentSourceDisplayDecals(pool *GeometryResidency, sh *nap.RestShape,
	part *spatialPart, skin *currentOrdinarySkinSlot, fw, fh int, target spatialTargetBorrow) (*currentDecalChain, cachedTexture, error) {
	var empty cachedTexture
	if pool == nil || pool.w != w || part == nil || part.currentLight == nil ||
		part.currentDecals == nil || part.currentLight.specularProgram != part.currentDecals.secondary || !target.domain || target.profile != sourceDisplayMIXTypedADD {
		return nil, empty, unboundCurrentDecal("typed Type1 requires same-Window operands and actual profile3")
	}
	if _, err := target.resolve(w); err != nil {
		return nil, empty, err
	}
	actual, err := w.RendererIdentity()
	if err != nil {
		return nil, empty, err
	}
	if actual.Backend != RendererForwardPlus || actual.Method != "forward_plus" || actual.Driver != "vulkan" {
		return nil, empty, unboundCurrentDecal("typed Type1 requires actual Forward+ Vulkan")
	}
	if skin != nil {
		if _, err := skin.nativeData(); err != nil {
			return nil, empty, err
		}
		if skin.owner.pool != pool {
			return nil, empty, unboundCurrentDecal("typed Type1 Skin belongs to another geometry pool")
		}
	}
	if err := currentSourceDisplayType1Geometry(sh, part.currentDecals, skin); err != nil {
		return nil, empty, err
	}
	return prepareCurrentDefaultDecalsSource(pool, sh, part, skin, fw, fh, target)
}

func prepareCurrentDefaultDecalsSource(pool *GeometryResidency, sh *nap.RestShape,
	part *spatialPart, skin *currentOrdinarySkinSlot, fw, fh int, target spatialTargetBorrow) (*currentDecalChain, cachedTexture, error) {
	var empty cachedTexture
	if err := pool.check(); err != nil {
		return nil, empty, err
	}
	if part == nil || part.currentLight == nil {
		return nil, empty, unboundCurrentDecal("typed receiver lacks the existing rigid primary")
	}
	chain := part.currentDecals
	if err := currentDefaultDecalChainSource(sh, chain, skin); err != nil {
		return nil, empty, err
	}
	chain.base, chain.baseName = sh.Texturing.Textures[0], sh.TextureFiles[0]
	base, known, err := chain.base.ObserveCurrentSourceTexture()
	if err != nil {
		return nil, empty, err
	}
	var texture cachedTexture
	if !chain.diffuseBase {
		if !known || base == nil {
			return nil, empty, unboundCurrentDecal("typed BASE has no established physical source")
		}
		texture, err = currentOrdinaryEnvironmentTexture(pool, base)
		if err != nil {
			return nil, empty, err
		}
	}
	chain.baseSource, chain.baseTexture = base, texture
	pass := &chain.passes[0]
	pass.descriptor, pass.name = sh.Texturing.Textures[6], sh.TextureFiles[6]
	if pass.descriptor.Enabled {
		pass.source, known, err = pass.descriptor.ObserveCurrentSourceTexture()
		if err != nil {
			return nil, empty, err
		}
		if !known {
			return nil, empty, unboundCurrentDecal("typed DECAL0 source pointer is unobserved")
		}
		if pass.source != nil {
			sampler, err := pool.w.CaptureCurrentOrdinarySampler(pass.descriptor.Filter, pass.descriptor.Clamp)
			if err != nil {
				return nil, empty, err
			}
			pass.texture, err = currentOrdinaryEnvironmentTexture(pool, pass.source)
			if err != nil {
				return nil, empty, err
			}
			coordinate := "UV"
			if pass.descriptor.UVSet == 1 {

				if skin == nil && needsRigidUpload(sh.CurrentGeometryData()) {
					set := pass.descriptor.UVSet
					part.auxUVSet = &set
					part.auxUV = make([][2]float32, len(sh.Positions))
					for i, uv := range sh.Data.UVSets[set] {
						part.auxUV[i] = [2]float32{uv.X, uv.Y}
					}
				}
				coordinate = "UV2"
			}
			pass.code, err = pool.w.unitShaderCompiler().ordinaryDecalSamplerShader(sh, pass, coordinate, &sampler)
			if err == nil && chain.secondary {
				pass.code, err = currentDecalSecondaryOutput(pass.code, "ALBEDO=v.rgb*current_primary0.rgb;")
			}
			if err != nil {
				return nil, empty, err
			}
		}
	}

	chain.fog = currentDecalPass{descriptor: chain.base, name: chain.baseName, texture: texture}
	if target.domain {
		chain.fog.sourceDisplay, err = pool.w.emitSourceDisplayType1Multiply(target, sh, chain, skin, fw, fh)
		chain.fog.code = chain.fog.sourceDisplay.code
	} else {
		chain.fog.code, err = currentDecalFogShader(sh, texture, fw, fh)
	}
	if err != nil {
		return nil, empty, err
	}
	return chain, texture, nil
}

func currentOrdinaryDecalRetained(part *spatialPart, prepared *currentDecalChain) error {
	chain := part.currentDecals
	if !chain.typed() || !prepared.typed() || chain.diffuseBase != prepared.diffuseBase || len(chain.passes) != 1 || len(prepared.passes) != 1 {
		return unboundCurrentDecal("retained typed draw lost its physical DECAL0 chain")
	}
	old, next := &chain.passes[0], &prepared.passes[0]
	if chain.secondary != prepared.secondary || old.slot != 6 || next.slot != 6 ||
		(old.code != "" && next.code != "" && old.code != next.code) || chain.fog.code != prepared.fog.code ||
		chain.fog.sourceDisplay != prepared.fog.sourceDisplay {
		return unboundCurrentDecal("typed DECAL0 changed beyond its retained program")
	}
	return nil
}

func (l *Land) publishCurrentOrdinaryDecals(sh *nap.RestShape, part *spatialPart, prepared *currentDecalChain, environment bool) error {
	return l.window.publishCurrentOrdinaryDecals(sh, part, prepared, environment, func(p *spatialPart) error { return l.bindUnitMapFog(p, [3]float32{}) })
}

func (w *Window) publishCurrentOrdinaryDecals(sh *nap.RestShape, part *spatialPart, prepared *currentDecalChain, environment bool, bindLegacyMapFog func(*spatialPart) error) error {
	if part.mesh == nil || part.material == nil || prepared == nil {
		return errors.New("typed DECAL publication lacks its actual mesh/material")
	}
	if err := currentOrdinaryDecalRetained(part, prepared); err != nil {
		return err
	}
	chain := part.currentDecals
	pass, next := &chain.passes[0], &prepared.passes[0]
	active := next.descriptor.Enabled && next.source != nil
	wasPublished := chain.published
	sameBase := wasPublished && !chain.diffuseBase && chain.baseSource.SameSource(prepared.baseSource) &&
		chain.baseTexture.ref == prepared.baseTexture.ref
	sameDecal := wasPublished && pass.source != nil && next.source != nil &&
		pass.source.SameSource(next.source) && pass.texture.ref == next.texture.ref
	chain.published = false

	if !wasPublished || chain.fog.material == nil || active && pass.material == nil {
		if active {
			pass.code, pass.texture = next.code, next.texture
		}
		chain.fog.texture = prepared.fog.texture
		if err := w.createCurrentDecals(sh, part, active, bindLegacyMapFog); err != nil {
			return err
		}
		sameBase, sameDecal = false, false
	}
	if !chain.diffuseBase && (!sameBase || part.currentBaseTexture != prepared.baseTexture.ref) {
		if err := bindSpatialTexture(part, "albedo_tex", prepared.baseTexture); err != nil {
			return err
		}
		part.currentBaseTexture = prepared.baseTexture.ref
	}
	s := scene{w: w}
	if active {
		if !sameDecal {
			if err := bindSpatialMaterialTexture(part, pass.material, "albedo_tex", "albedo", next.texture); err != nil {
				return err
			}
		}
		if err := updateSpatialMaterialUV(&s, pass.material, &pass.mapping, next.descriptor); err != nil {
			return err
		}
	}
	if !chain.diffuseBase {
		if !sameBase {
			if err := bindSpatialMaterialTexture(part, chain.fog.material, "albedo_tex", "albedo", prepared.baseTexture); err != nil {
				return err
			}
		}
		if err := updateSpatialMaterialUV(&s, chain.fog.material, &chain.fog.mapping, prepared.base); err != nil {
			return err
		}
	}
	pass.enabled = active
	if err := linkCurrentMaterialPasses(&s, part, environment); err != nil {
		return err
	}
	if s.err != nil {
		return s.err
	}
	pass.descriptor, pass.name, pass.source = next.descriptor, next.name, next.source
	if active {
		pass.texture, pass.code = next.texture, next.code
	}
	chain.base, chain.baseName = prepared.base, prepared.baseName
	chain.baseSource, chain.baseTexture = prepared.baseSource, prepared.baseTexture
	chain.fog.descriptor, chain.fog.texture = prepared.base, prepared.baseTexture
	chain.published, chain.issue = true, ""
	return nil
}

func currentMaterialBaseSource(sh *nap.RestShape, refuse func(string) error) error {
	if sh.TextureFiles[0] != "" {
		return nil
	}
	base, known, err := sh.Texturing.Textures[0].ObserveCurrentSourceTexture()
	if err != nil {
		return err
	}
	if !known || base == nil {
		return refuse("nameless BASE has no established physical source")
	}
	return nil
}
