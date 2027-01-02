//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

func unboundCurrentUnitRigid(detail string) error {
	return &refusedMaterial{nap.UnsupportedCurrent{Operation: "CURRENT rigid Unit: " + detail}}
}

func (l *Land) bindCurrentUnitRigid(tree *nap.CurrentTree, pose *nap.Pose, shape *nap.RestShape, source string, part *spatialPart, class int32, plotSize float32, shift vec3) (cachedTexture, error) {
	var inputs currentRigidDrawOperands
	if tree != nil && pose != nil && shape != nil {
		inputs = currentRigidTreeOperands{tree: tree, pose: pose, object: int(shape.Object)}
	}
	return l.bindCurrentUnitRigidOperands(inputs, tree, shape, source, part, class, plotSize, shift)
}

func (l *Land) bindCurrentUnitRigidOperands(inputs currentRigidDrawOperands, tree *nap.CurrentTree, shape *nap.RestShape, source string, part *spatialPart, class int32, plotSize float32, shift vec3) (texture cachedTexture, err error) {
	return l.currentDrawContext(plotSize, shift).bindCurrentUnitRigidOperands(inputs, tree, shape, source, part, class)
}

func (c currentDrawContext) bindCurrentUnitRigidOperands(inputs currentRigidDrawOperands, tree *nap.CurrentTree, shape *nap.RestShape, source string, part *spatialPart, class int32) (texture cachedTexture, err error) {
	if part == nil {
		return texture, unboundCurrentUnitRigid("missing the retained Unit part")
	}

	defer func() {
		if err == nil {
			return
		}
		part.visible = false
		if part.node != nil {
			s := scene{w: c.window}
			s.set(part.node, "set_visible", false)
			err = errors.Join(err, s.err)
		}
	}()
	if inputs == nil || shape == nil {
		return texture, unboundCurrentUnitRigid("missing the exact CURRENT draw inputs")
	}
	if c.unitParent == nil {
		return texture, unboundCurrentUnitRigid("missing the existing Unit figure visibility root")
	}
	if h := part.rigidUniforms; tree == nil && h != nil && h.unitBase != nil {
		if row, ok := inputs.(*nap.CurrentRigidDrawObservation); ok && row != nil {
			if tex, accepted, err := c.repeatUnitBase(h.unitBase, row, shape, part, class); accepted {
				return tex, err
			}
		}
	}
	return c.bindCurrentRigidProfileOperands(inputs, tree, shape, source, part, class, true, false, false, nil, nap.CurrentEffectProvenance{})
}

func currentRigidDirectionalBinding(tree *nap.CurrentTree, object int) (nap.CurrentBoundLight, error) {
	if tree == nil {
		return nap.CurrentBoundLight{}, unboundCurrentUnitRigid("missing the frozen Geometry light state")
	}
	return currentRigidDirectionalOperands(currentRigidTreeOperands{tree: tree, object: object})
}

func currentRigidDirectionalOperands(inputs currentRigidDrawOperands) (nap.CurrentBoundLight, error) {
	if inputs == nil {
		return nap.CurrentBoundLight{}, unboundCurrentUnitRigid("missing the frozen Geometry light state")
	}
	lights, err := inputs.LightBindings()
	if err != nil {
		return nap.CurrentBoundLight{}, err
	}
	if len(lights) != 1 || lights[0].Kind != nap.DynamicDirectionalLight {
		kinds := make([]nap.DynamicEffectKind, len(lights))
		for i, l := range lights {
			kinds[i] = l.Kind
		}
		return nap.CurrentBoundLight{}, unboundCurrentUnitRigid(fmt.Sprintf("requires exactly one physical directional binding, got %v", kinds))
	}
	if err := lights[0].Admit(); err != nil {
		return nap.CurrentBoundLight{}, err
	}
	return lights[0], nil
}

func currentUnitRigidLighting(tree *nap.CurrentTree, object int) (nap.CurrentBoundLight, currentRigidLightlessObservation, error) {
	if tree == nil {
		return nap.CurrentBoundLight{}, currentRigidLightlessObservation{}, unboundCurrentUnitRigid("missing the frozen Geometry light state")
	}
	return currentUnitRigidLightingOperands(currentRigidTreeOperands{tree: tree, object: object})
}

func currentUnitRigidLightingOperands(inputs currentRigidDrawOperands) (nap.CurrentBoundLight, currentRigidLightlessObservation, error) {
	if inputs == nil {
		return nap.CurrentBoundLight{}, currentRigidLightlessObservation{}, unboundCurrentUnitRigid("missing the frozen Geometry light state")
	}
	lights, err := inputs.LightBindings()
	if err != nil {
		return nap.CurrentBoundLight{}, currentRigidLightlessObservation{}, err
	}
	if len(lights) == 0 {
		lightless, err := observeCurrentRigidLightlessOperands(inputs)
		return nap.CurrentBoundLight{}, lightless, err
	}
	light, err := currentRigidDirectionalOperands(inputs)
	return light, currentRigidLightlessObservation{}, err
}

func currentUnitRigidSource(sh *nap.RestShape) (*nap.CurrentSourceTextureObservation, error) {
	return currentUnitDefaultSource(sh, nil)
}

func currentUnitDefaultSkinGeometry(sh *nap.RestShape, skin *currentOrdinarySkinSlot) bool {
	return skin != nil && sh != nil && sh.Bones > 0 && sh.Coordinates == nap.ShapeModelLocal &&
		skin.owner != nil && skin.ready.Load() && len(sh.Positions) == skin.layout.VertexCount &&
		len(sh.Normals) == len(sh.Positions) && len(skin.normalInput) == len(sh.Positions)
}

func currentSkinVertexDiffuse(sh *nap.RestShape, skin *currentOrdinarySkinSlot) bool {
	return currentUnitDefaultSkinGeometry(sh, skin) && skin.layout.FVF&0x40 != 0 &&
		len(skin.colors) == len(sh.Positions) && len(sh.Data.VertexColors) == len(sh.Positions) &&
		sh.Raster.Vertex != nil && sh.Raster.Vertex.Vertex == 2
}

func currentUnitMixAlpha(alpha *nap.NIFAlphaPropertyRaw, mode string) bool {
	return alpha != nil && alpha.Flags&1 != 0 && mode == "blend_mix" && alpha.Flags&0xc000 == 0
}

func currentUnitDefaultSource(sh *nap.RestShape, skin *currentOrdinarySkinSlot) (*nap.CurrentSourceTextureObservation, error) {
	geometry := sh != nil && sh.Bones == 0 && len(sh.Data.Normals) == len(sh.Positions)

	colored := geometry && sh.Raster.Vertex != nil && sh.Raster.Vertex.Vertex == 2 &&
		sh.Data.HasVertexColors && len(sh.Data.VertexColors) == len(sh.Positions)
	if skin != nil {
		geometry = currentUnitDefaultSkinGeometry(sh, skin)
		colored = currentSkinVertexDiffuse(sh, skin)
	}
	if !geometry || sh.Shader != "" || sh.SkinIssue != "" ||
		sh.Raster.Vertex == nil || (sh.Raster.Vertex.Vertex != 0 && !colored) || sh.Raster.Vertex.Light != 1 ||
		sh.Material == nil || !currentRigidSpecularQualified(sh) ||
		sh.Texturing == nil || sh.Texturing.ApplyMode != 2 || len(sh.Texturing.Textures) == 0 ||
		len(sh.Positions) == 0 {
		if sh != nil {
			return nil, unboundCurrentUnitRigid(fmt.Sprintf("unsupported ordinary shape %d %q geometry=%v skinned=%v shader=%q skin=%q vertex=%+v textures=%q",
				sh.Object, sh.Name, geometry, skin != nil, sh.Shader, sh.SkinIssue, sh.Raster.Vertex, sh.TextureFiles))
		}
		return nil, unboundCurrentUnitRigid("requires MCS0 or complete MCS2, LIGHT1 MODULATE BASE with source NORMAL and no secondary")
	}
	return currentUnitBaseSource(sh, skin)
}

func currentUnitBaseSource(sh *nap.RestShape, skin *currentOrdinarySkinSlot) (*nap.CurrentSourceTextureObservation, error) {
	mode, _, err := spatialBlend(sh.Alpha)
	if err != nil {
		return nil, err
	}

	unblended := currentOpaqueAlpha(sh.Alpha) || currentTestOnlyAlpha(sh.Alpha)
	additive := sourceDisplayOrdinaryOneOneCandidate(sh)
	if additive {
		if _, err := sourceDisplayOrdinaryOneOneAlpha(sh.Alpha); err != nil {
			return nil, err
		}
	}

	if spatialWeightedOutput(sh) && sh.Alpha.Flags&0xc000 == 0 {
		additive = true
	}
	if !unblended && !additive && !currentUnitMixAlpha(sh.Alpha, mode) {
		var flags uint16
		var threshold uint8
		if sh.Alpha != nil {
			flags, threshold = sh.Alpha.Flags, sh.Alpha.Threshold
		}
		return nil, unboundCurrentUnitRigid(fmt.Sprintf(
			"requires SRC_ALPHA/INV_SRC_ALPHA or no blend, each with an optional alpha test (object=%d name=%q bones=%d alpha_present=%t flags=0x%04x threshold=%d blend_mode=%q)",
			sh.Object, sh.Name, sh.Bones, sh.Alpha != nil, flags, threshold, mode))
	}
	base := &sh.Texturing.Textures[0]
	if !base.Enabled {
		return nil, unboundCurrentUnitRigid("BASE requires an enabled Map0")
	}
	if _, err := spatialFilter(base.Filter); err != nil || (base.Clamp != 0 && base.Clamp != 3) {
		return nil, unboundCurrentUnitRigid("BASE requires a supported filter and Clamp0/3")
	}
	if int(base.UVSet) >= len(sh.Data.UVSets) || len(sh.Data.UVSets[base.UVSet]) != len(sh.Positions) {
		return nil, unboundCurrentUnitRigid("BASE lost its source UV topology")
	}

	hasGlow := skin != nil && currentSkinGlowReader(sh)
	hasDecal, hasGloss := false, false
	for slot := range sh.Texturing.Textures {
		if slot == 0 {
			continue
		}
		descriptor := &sh.Texturing.Textures[slot]
		source, known, err := descriptor.ObserveCurrentSourceTexture()
		if err != nil {
			return nil, err
		}
		if descriptor.Enabled || known {
			switch slot {
			case 3:
				if !known {
					return nil, unboundCurrentUnitRigid("dormant GLOSS has no established physical source slot")
				}
				hasGloss = true
			case 4:
				if !hasGlow || !known || source == nil {
					return nil, unboundCurrentUnitRigid("GLOW lacks an active CPU Skin GLOSS chain or physical Map4")
				}
				if _, err := currentEnvironmentGlowMap(sh); err != nil {
					return nil, err
				}
			case 6:
				hasDecal = true
			default:
				return nil, unboundCurrentUnitRigid("reached another established material stage")
			}
		}
	}
	for slot, name := range sh.TextureFiles {
		if slot != 0 && name != "" {
			switch slot {
			case 3:
				if !hasGloss {
					return nil, unboundCurrentUnitRigid("authored GLOSS has no established physical source slot")
				}
			case 4:
				if !hasGlow {
					return nil, unboundCurrentUnitRigid("authored GLOW has no active CPU Skin GLOSS chain")
				}
			case 6:
				hasDecal = true
			default:
				return nil, unboundCurrentUnitRigid("reached another authored material stage")
			}
		}
	}
	if sh.Raster.Vertex.Vertex == 2 && (hasGloss || hasDecal) {
		return nil, unboundCurrentUnitRigid("vertex diffuse Unit requires a single BASE pass")
	}

	if additive && (hasGloss || hasDecal) {
		return nil, unboundCurrentUnitRigid("additive BASE requires a single material pass")
	}

	if base.HasTransform {
		if _, _, err := uvRows(base.Transform); err != nil {
			return nil, unboundCurrentUnitRigid(err.Error())
		}
	}
	if hasGloss && hasDecal {
		gloss := sh.Texturing.Textures[3]
		if err := validateEnvironmentMap(gloss); err != nil {
			return nil, err
		}
		if gloss.UVSet != 0 {
			return nil, unboundCurrentUnitRigid("combined GLOSS requires shared UV0")
		}
	}
	if hasDecal {
		if err := currentDefaultDecalSource(sh, skin); err != nil {
			return nil, err
		}
	}
	return currentUnitAdmittedBase(base)
}

func currentUnitAdmittedBase(base *nap.NIFTextureDescriptorRaw) (*nap.CurrentSourceTextureObservation, error) {
	source, known, err := base.ObserveCurrentSourceTexture()
	if err != nil {
		return nil, err
	}
	if !known || source == nil {
		return nil, unboundCurrentUnitRigid("BASE has no established non-NULL physical source")
	}
	return source, nil
}

func currentUnitRigidEnvironmentScope(sh *nap.RestShape, chain *currentDecalChain, environment *nap.CurrentEffectObservation, projected []*nap.CurrentEffectObservation) error {
	if environment == nil {
		return nil
	}
	if len(projected) != 0 {
		if len(projected) != 1 || projected[0] == nil || chain == nil {
			return unboundCurrentUnitRigid("ENV/Type1 requires one observed projected entry and its established DECAL0 material")
		}
		return currentSourceDisplayType1Source(sh, chain)
	}
	if chain != nil {
		return currentOrdinaryDecalChainSource(sh, chain)
	}

	_, _, err := currentOrdinaryEnvironmentShape(sh, nil)
	return err
}

func currentUnitRigidShader(sh *nap.RestShape, part *spatialPart, fw, fh int) (string, int, error) {
	return currentUnitDefaultShader(sh, part, nil, fw, fh)
}

func currentUnitDefaultShader(sh *nap.RestShape, part *spatialPart, skin *currentOrdinarySkinSlot, fw, fh int) (string, int, error) {
	return (*shaderTextCache)(nil).currentUnitDefaultShader(sh, part, skin, fw, fh)
}

func (cache *shaderTextCache) currentUnitDefaultShader(sh *nap.RestShape, part *spatialPart, skin *currentOrdinarySkinSlot, fw, fh int) (string, int, error) {
	return cache.selectUnitDefaultShader(sh, part, skin, fw, fh, false)
}

func currentUnitEmptyMaps(sh *nap.RestShape) bool {
	if sh == nil || sh.Texturing == nil || sh.Texturing.ApplyMode != 2 || len(sh.Texturing.Textures) == 0 || sh.Texturing.Textures[0].Enabled {
		return false
	}
	for i := range sh.Texturing.Textures {
		m := &sh.Texturing.Textures[i]
		if m.Enabled {
			return false
		}
		if _, known, err := m.ObserveCurrentSourceTexture(); err != nil || known {
			return false
		}
	}
	for _, file := range sh.TextureFiles {
		if file != "" {
			return false
		}
	}
	return true
}

func (cache *shaderTextCache) selectUnitDefaultShader(sh *nap.RestShape, part *spatialPart, skin *currentOrdinarySkinSlot, fw, fh int, deferStreams bool) (string, int, error) {
	if _, err := currentUnitDefaultSource(sh, skin); err != nil {
		return "", 0, err
	}
	if part == nil || part.currentDecals != nil || part.currentEnvironment != nil {
		return "", 0, unboundCurrentUnitRigid("requires a fresh prepared Unit material")
	}

	if _, err := currentDefaultDecalProgram(sh, part, skin); err != nil {
		return "", 0, err
	}
	return cache.emitDefaultPrimary(sh, part, fw, fh, deferStreams)
}

func (cache *shaderTextCache) selectUnitSkinSpecularShader(sh *nap.RestShape, part *spatialPart, skin *currentOrdinarySkinSlot, fw, fh int) (string, int, error) {
	if _, err := currentSkinSpecularSource(sh); err != nil {
		return "", 0, err
	}
	if !currentUnitDefaultSkinGeometry(sh, skin) || part == nil || part.currentDecals != nil || part.currentEnvironment != nil {
		return "", 0, unboundCurrentUnitRigid("requires a fresh prepared Unit material")
	}
	code, slot, err := cache.emitDefaultPrimary(sh, part, fw, fh, false)
	if err == nil {
		code, err = currentSkinSpecularOutput(code, part)
	}
	return code, slot, err
}

func (cache *shaderTextCache) emitDefaultPrimary(sh *nap.RestShape, part *spatialPart, fw, fh int, deferStreams bool) (string, int, error) {

	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return "", 0, err
	}
	if deferStreams {
		part.currentLight = &currentRigidLight{vertexDiffuse: sh.Raster.Vertex.Vertex == 2}
	} else {
		prepareCurrentPrimaryStreams(sh, part)
	}
	if chain := part.currentDecals; chain != nil && chain.diffuseBase {
		raw, slot, err := currentRigidSurfaceShader(sh, raster, spatialCurrentPrimary, &currentRigidSurfaceReader{slot: -1})
		if err != nil {
			return "", slot, err
		}
		code, err := currentEnvironmentPrimaryOutput(emitCurrentPrimaryShader(raw, part, fw, fh), sh.Alpha, chain)
		return code, slot, err
	}
	key := shaderTextKey{unit: true, source: raster, clamp: sh.Texturing.Textures[0].Clamp, filter: sh.Texturing.Textures[0].Filter, fw: fw, fh: fh, split: part.currentDecals != nil, flags: sh.Alpha.Flags, threshold: sh.Alpha.Threshold}
	code, err := cache.emit(key, func() (string, error) {
		raw, _, err := currentRigidSurfaceShader(sh, raster, spatialCurrentPrimary, &currentRigidSurfaceReader{slot: 0})
		if err != nil {
			return "", err
		}
		code := emitCurrentPrimaryShader(raw, part, fw, fh)
		if spatialWeightedOutput(sh) {
			return currentOrdinaryAdditiveBaseOutputAlpha(code, sh.Alpha)
		}
		if sourceDisplayOrdinaryOneOneCandidate(sh) {
			return currentRetainedBaseOutput(code, sh.Alpha, true)
		}
		return currentEnvironmentPrimaryOutput(code, sh.Alpha, part.currentDecals)
	})
	return code, 0, err
}

func currentUnitRigidLightlessShader(sh *nap.RestShape, part *spatialPart, fw, fh int, lightless currentRigidLightlessObservation) (string, int, error) {
	return (*shaderTextCache)(nil).currentUnitRigidLightlessShader(sh, part, fw, fh, lightless)
}

func (cache *shaderTextCache) currentUnitRigidLightlessShader(sh *nap.RestShape, part *spatialPart, fw, fh int, lightless currentRigidLightlessObservation) (string, int, error) {
	if _, err := currentUnitRigidSource(sh); err != nil {
		return "", 0, err
	}
	if part == nil || part.currentLight != nil || part.currentDecals != nil || part.currentEnvironment != nil {
		return "", 0, unboundCurrentUnitRigid("requires a fresh prepared Unit material")
	}

	var probe spatialPart
	if _, err := currentOrdinaryDecalProgram(sh, &probe); err != nil {
		return "", 0, err
	}
	if probe.currentDecals != nil {
		return "", 0, unboundCurrentUnitRigid("established DECAL0 requires its qualified lightless material receiver")
	}

	return cache.currentFlagRigidShaderStream(nil, sh, part, fw, fh, lightless)
}

func (lights currentRigidLightlessObservation) checkUnitEnvironment(environment *nap.CurrentEffectObservation) error {
	if lights.complete && environment != nil {
		return unboundCurrentUnitRigid("reached ENV is outside the physical BASE/DECAL0 profile")
	}
	return nil
}
