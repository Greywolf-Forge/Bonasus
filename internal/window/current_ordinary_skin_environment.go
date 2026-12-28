//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"slices"

	"bonasusx5/internal/nap"
)

type currentEnvironmentUVStreams uint8

const (
	currentEnvironmentRigidUV2 currentEnvironmentUVStreams = iota
	currentEnvironmentSkinUV0
	currentEnvironmentPlotSkinUV2
	currentEnvironmentDecalUV0
)

func (streams currentEnvironmentUVStreams) readers() (string, string, error) {
	switch streams {
	case currentEnvironmentRigidUV2, currentEnvironmentPlotSkinUV2:
		return "UV", "UV2", nil
	case currentEnvironmentSkinUV0:
		return "UV", "UV", nil
	case currentEnvironmentDecalUV0:
		return "UV", "", nil
	default:
		return "", "", unboundCurrentEnvironment("unknown physical BASE/GLOSS UV binding")
	}
}

func currentOrdinarySkinMaterialSource(sh *nap.RestShape, inputs currentRigidDrawOperands, scopedSampler bool) (int, *nap.CurrentEffectObservation, error) {
	if inputs == nil {
		return -1, nil, errors.New("ordinary Skin material lacks its physical effect operands")
	}
	environment, err := inputs.Environment()
	if err != nil {
		return -1, nil, err
	}
	if environment != nil {

		if sh == nil || sh.Specular == nil {
			return -1, nil, unboundCurrentEnvironment("ordinary Skin requires observed Specular OFF")
		}
		_, _, err := currentSkinEnvironmentShape(sh)
		return 0, environment, err
	}
	slot, err := currentOrdinarySkinBaseMaterialSource(sh, scopedSampler)
	return slot, nil, err
}

func currentOrdinarySkinPrimary(sh *nap.RestShape) error {
	if sh != nil && !currentRigidSpecularQualified(sh) {
		_, err := currentSkinSpecularSource(sh)
		return err
	}
	return currentOrdinaryBaseMaterialPrimary(sh)
}

func currentOrdinarySkinBaseMaterialSource(sh *nap.RestShape, scopedSampler bool) (int, error) {
	if err := currentOrdinarySkinPrimary(sh); err != nil {
		return -1, err
	}
	return currentOrdinaryBaseMaterialMapReaders(sh, skinBaseWithoutEnv, scopedSampler)
}

func currentSkinEnvironmentShape(sh *nap.RestShape) (nap.NIFTextureDescriptorRaw, nap.NIFTextureDescriptorRaw, error) {
	return currentSkinEnvironmentChainShape(sh, nil)
}

func currentSkinEnvironmentChainShape(sh *nap.RestShape, chain *currentDecalChain) (nap.NIFTextureDescriptorRaw, nap.NIFTextureDescriptorRaw, error) {
	var zero nap.NIFTextureDescriptorRaw
	if chain != nil {
		if err := currentDefaultDecalChainSource(sh, chain, chain.skin); err != nil {
			return zero, zero, err
		}
	}
	if err := currentOrdinaryBaseMaterialPrimary(sh); err != nil {
		return zero, zero, err
	}
	if sh.Bones == 0 || sh.SkinIssue != "" || sh.Coordinates != nap.ShapeModelLocal ||
		sh.Raster.Vertex.Vertex != 0 || (sh.Specular != nil && sh.Specular.Flags&1 != 0) ||
		len(sh.Positions) == 0 || len(sh.Normals) != len(sh.Positions) || (len(sh.Data.VertexColors) != 0 && len(sh.Data.VertexColors) != len(sh.Positions)) ||
		(len(sh.Data.UVSets) != 1 && (chain == nil || len(sh.Data.UVSets) != 2)) || len(sh.Data.UVSets[0]) != len(sh.Positions) {
		return zero, zero, unboundCurrentEnvironment("CPU Skin requires its real MCS0/LIGHT1 P/N/UV0 and no enabled Specular")
	}
	if !currentOpaqueAlpha(sh.Alpha) {
		if _, err := sourceDisplayEnvironmentAlpha(sh.Alpha); err != nil {
			return zero, zero, err
		}
	}
	if sh.Texturing == nil || sh.Texturing.ApplyMode != 2 || len(sh.Texturing.Textures) <= 3 {
		return zero, zero, unboundCurrentEnvironment("CPU Skin requires its authored MODULATE BASE/GLOSS readers")
	}
	glow := currentSkinGlowReader(sh)
	if glow {
		if _, err := currentEnvironmentGlowMap(sh); err != nil {
			return zero, zero, err
		}
	}
	for slot, descriptor := range sh.Texturing.Textures {
		if slot != 0 && slot != 3 && (slot != 6 || chain == nil) && (slot != 4 || !glow) && descriptor.Enabled {
			return zero, zero, unboundCurrentEnvironment("CPU Skin BASE/GLOSS reached another enabled material stage")
		}
	}
	for slot, name := range sh.TextureFiles {
		if slot != 0 && slot != 3 && (slot != 6 || chain == nil) && (slot != 4 || !glow) && name != "" {
			return zero, zero, unboundCurrentEnvironment("CPU Skin BASE/GLOSS reached another authored material stage")
		}
	}
	base, gloss := sh.Texturing.Textures[0], sh.Texturing.Textures[3]
	for _, descriptor := range []nap.NIFTextureDescriptorRaw{base, gloss} {
		if descriptor.UVSet != 0 || !currentEnvironmentMapSampler(descriptor) {
			return zero, zero, unboundCurrentEnvironment("CPU Skin BASE/GLOSS requires UV0, Filter1/2 and Clamp0/3")
		}
		if descriptor.HasTransform {
			if _, _, err := uvRows(descriptor.Transform); err != nil {
				return zero, zero, unboundCurrentEnvironment(err.Error())
			}
		}
	}
	return base, gloss, nil
}

func currentSkinEnvironmentBinding(w *Window, sh *nap.RestShape, skin *currentOrdinarySkinSlot) error {
	return currentSkinEnvironmentChainBinding(w, sh, skin, nil)
}

func currentSkinEnvironmentChainBinding(w *Window, sh *nap.RestShape, skin *currentOrdinarySkinSlot, chain *currentDecalChain) error {
	if chain != nil && (chain.skin != skin || skin == nil) {
		return unboundCurrentEnvironment("CPU Skin ENV and DECAL owners differ")
	}
	if _, _, err := currentSkinEnvironmentChainShape(sh, chain); err != nil {
		return err
	}
	if w == nil || skin == nil || skin.owner == nil || skin.owner.pool == nil || skin.owner.pool.w != w ||
		int(skin.layout.UVCount) != len(sh.Data.UVSets) || skin.layout.VertexCount != len(sh.Positions) ||
		len(skin.positions) != len(sh.Positions) || len(skin.normals) != len(sh.Positions) ||
		len(skin.normalInput) != len(sh.Positions) ||
		(skin.layout.UVCount == 1 && len(skin.auxUV) != 0) ||
		(skin.layout.UVCount >= 2 && !slices.EqualFunc(skin.auxUV, sh.Data.UVSets[1], sameMeshSourceUV)) ||
		!slices.EqualFunc(skin.uv, sh.Data.UVSets[0], sameMeshSourceUV) {
		return errors.New("CPU Skin ENV lost its completed physical P/N/UV0 owner")
	}
	data := sh.CurrentGeometryData()
	if data == nil {
		return errors.New("CPU Skin ENV lost its physical Data")
	}
	borrow, err := data.DrawBorrow()
	if err != nil {
		return err
	}
	if !skin.owner.borrow.SameOwner(borrow) {
		return errors.New("CPU Skin ENV changed its completed Data/stream owner")
	}
	_, err = skin.nativeData()
	return err
}

func (c currentDrawContext) prepareSkinEnvironment(pool *GeometryResidency, sh *nap.RestShape,
	part *spatialPart, effect *nap.CurrentEffectObservation, target spatialTargetBorrow) (*currentEnvironmentPass, cachedTexture, error) {
	var empty cachedTexture
	if pool == nil || pool.w != c.window || part == nil || part.currentLight == nil ||
		part.currentLight.specularProgram {
		return nil, empty, unboundCurrentEnvironment("CPU Skin ENV lost its existing primary/material owner")
	}
	if err := currentSkinEnvironmentChainBinding(c.window, sh, part.currentSkin, part.currentDecals); err != nil {
		return nil, empty, err
	}
	if target.domain {
		return c.window.prepareCurrentOrdinaryEnvironmentSrcAlphaADDUV(pool, sh, part, effect, c.environmentTarget, currentEnvironmentSkinUV0)
	}
	return prepareCurrentEnvironmentSource(pool, sh, part, effect, target, currentEnvironmentSkinUV0)
}

func (w *Window) currentSkinEnvironmentDevice() error {
	caps, err := w.ObserveSourceDeviceCapabilities()
	if err != nil {
		return err
	}
	if err = caps.Validate(); err != nil {
		return err
	}
	if caps.MaxTextureBlendStages < 3 || caps.MaxSimultaneousTextures < 3 {
		return unboundCurrentEnvironment("CPU Skin ENV/GLOSS/BASE-alpha exceeds the actual source reader budgets")
	}
	for sampler := uint32(0); sampler < 3; sampler++ {
		if err = w.requireCurrentSamplerSRGB(sampler, 0); err != nil {
			return err
		}
	}
	return nil
}
