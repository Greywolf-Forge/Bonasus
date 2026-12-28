//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"math"

	"bonasusx5/internal/nap"
)

func currentOrdinarySpecularSource(sh *nap.RestShape) (*nap.CurrentSourceTextureObservation, error) {
	return currentOrdinarySpecularSourceProfile(sh, false, false)
}

func currentOrdinarySpecularEnvironmentSource(sh *nap.RestShape) (*nap.CurrentSourceTextureObservation, error) {
	return currentOrdinarySpecularSourceProfile(sh, true, false)
}

func currentSkinSpecularSource(sh *nap.RestShape) (*nap.CurrentSourceTextureObservation, error) {
	return currentOrdinarySpecularSourceProfile(sh, false, true)
}

func currentSpecularMaterial(sh *nap.RestShape, skin bool) error {
	if sh == nil || sh.Shader != "" || sh.Bones < 0 || (sh.Bones > 0) != skin || sh.SkinIssue != "" ||
		sh.Raster.Vertex == nil || sh.Raster.Vertex.Vertex != 0 || sh.Raster.Vertex.Light != 1 ||
		sh.Material == nil || sh.Specular == nil || sh.Specular.Flags&1 == 0 ||
		sh.Texturing == nil || sh.Texturing.ApplyMode != 2 || len(sh.Texturing.Textures) == 0 ||
		len(sh.Positions) == 0 || len(sh.Data.Normals) != len(sh.Positions) {
		return unboundCurrentSpecular("requires MCS0/LIGHT1 MODULATE BASE with source NORMAL and SPECULAR enabled")
	}

	for _, value := range []float32{sh.Material.Specular.X, sh.Material.Specular.Y, sh.Material.Specular.Z, sh.Material.Glossiness} {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return unboundCurrentSpecular("material Specular and Power must be finite")
		}
	}
	if sh.Material.Glossiness <= 0 {
		return unboundCurrentSpecular("positive secondary requires finite Power greater than zero")
	}
	return nil
}

func currentOrdinarySpecularSourceProfile(sh *nap.RestShape, environment, skin bool) (*nap.CurrentSourceTextureObservation, error) {
	if err := currentSpecularMaterial(sh, skin); err != nil {
		return nil, err
	}
	if skin && (!currentDefaultMaterial(sh) || environment) {
		return nil, unboundCurrentSpecular("CPU Skin requires the default BASE material")
	}
	if environment {
		if sh.Alpha != nil && sh.Alpha.Flags&0x201 != 0 {
			return nil, unboundCurrentSpecular("ENV requires the opaque source pass without alpha test")
		}
	} else {
		if _, err := spatialBodyRaster(sh, false); err != nil {
			return nil, err
		}
		mode, _, err := spatialBlend(sh.Alpha)
		if err != nil || mode != "blend_mix" {
			return nil, unboundCurrentSpecular("secondary requires opaque/MIX BASE")
		}
	}
	base := sh.Texturing.Textures[0]
	for slot, descriptor := range sh.Texturing.Textures {
		if slot == 0 || (environment && slot == 3) {
			continue
		}
		_, known, err := descriptor.ObserveCurrentSourceTexture()
		if err != nil {
			return nil, err
		}
		if descriptor.Enabled || known {
			return nil, unboundCurrentSpecular("reached another established material stage")
		}
	}
	for slot, name := range sh.TextureFiles {
		if slot != 0 && !(environment && slot == 3) && name != "" {
			return nil, unboundCurrentSpecular("reached another authored material stage")
		}
	}
	source, known, err := base.ObserveCurrentSourceTexture()
	if err != nil {
		return nil, err
	}

	if !base.Enabled && !environment && !skin && !known && !base.HasTransform &&
		(len(sh.TextureFiles) == 0 || sh.TextureFiles[0] == "") {
		return nil, nil
	}
	if !base.Enabled || base.HasTransform || base.Filter != 2 || (base.Clamp != 0 && base.Clamp != 3) {
		return nil, unboundCurrentSpecular("BASE requires enabled Filter2/Clamp0-or-3 and unchanged source UV")
	}
	if int(base.UVSet) >= len(sh.Data.UVSets) || len(sh.Data.UVSets[base.UVSet]) != len(sh.Positions) {
		return nil, unboundCurrentSpecular("BASE lost its retained source UV topology")
	}
	if !known || source == nil {
		return nil, unboundCurrentSpecular("BASE has no established non-NULL physical source")
	}
	if environment {
		if len(sh.Texturing.Textures) <= 3 {
			return nil, unboundCurrentSpecular("separate ENV has no physical GLOSS descriptor")
		}
		gloss := sh.Texturing.Textures[3]
		if !gloss.Enabled || gloss.HasTransform || gloss.Filter != 2 || (gloss.Clamp != 0 && gloss.Clamp != 3) {
			return nil, unboundCurrentSpecular("GLOSS requires enabled Filter2/Clamp0-or-3 and unchanged source UV")
		}
		if int(gloss.UVSet) >= len(sh.Data.UVSets) || len(sh.Data.UVSets[gloss.UVSet]) != len(sh.Positions) {
			return nil, unboundCurrentSpecular("GLOSS lost its retained source UV topology")
		}
		glossSource, known, err := gloss.ObserveCurrentSourceTexture()
		if err != nil {
			return nil, err
		}
		if !known || glossSource == nil {
			return nil, unboundCurrentSpecular("GLOSS has no established non-NULL physical source")
		}
	}
	return source, nil
}

func prepareCurrentOrdinarySpecularBase(pool *GeometryResidency, sh *nap.RestShape) (cachedTexture, error) {
	source, err := currentOrdinarySpecularSource(sh)
	if err != nil || source == nil {
		return cachedTexture{}, err
	}
	return currentOrdinaryEnvironmentTexture(pool, source)
}

func currentOrdinarySpecularShader(sh *nap.RestShape, part *spatialPart, fw, fh int) (string, int, error) {
	source, err := currentOrdinarySpecularSource(sh)
	if err != nil {
		return "", 0, err
	}
	if source != nil && currentOpaqueAlpha(sh.Alpha) {
		return currentOrdinarySpecularPrimaryShader(sh, part, fw, fh)
	}
	slot := -1
	if source != nil {
		slot = 0
	}
	code, err := currentOrdinaryBaseMaterialProgram(sh, part, fw, fh, slot)
	if err == nil {
		code, err = currentRetainedSpecularOutput(code, part, source != nil)
	}
	if err == nil {
		packCurrentPrimaryStreams(sh, part, nil)
	}
	return code, slot, err
}

func currentOrdinarySpecularEnvironmentShader(sh *nap.RestShape, part *spatialPart, fw, fh int) (string, int, error) {
	if _, err := currentOrdinarySpecularEnvironmentSource(sh); err != nil {
		return "", 0, err
	}
	return currentOrdinarySpecularPrimaryShader(sh, part, fw, fh)
}

func currentOrdinarySpecularPrimaryShader(sh *nap.RestShape, part *spatialPart, fw, fh int) (string, int, error) {
	if part == nil || part.currentDecals != nil || part.currentEnvironment != nil {
		return "", 0, unboundCurrentSpecular("positive secondary has no single prepared BASE pass")
	}
	code, slot, err := currentRigidPrimaryShader(sh, part, fw, fh, true)
	if err != nil {
		return "", 0, err
	}
	code, err = currentOrdinarySpecularBaseOutput(code)
	if err == nil {
		part.currentLight.specularProgram = true
	}
	return code, slot, err
}

func currentOrdinarySpecularState(state OrdinaryLightingState) error {
	if !state.Observed {
		return unboundCurrentSpecular("ordinary lighting state is unobserved")
	}
	if !state.ColorVertex || !state.LocalViewer || state.SpecularMaterialSource != 2 {
		return unboundCurrentSpecular("requires observed COLORVERTEX/LOCALVIEWER and SpecularMaterialSource2")
	}
	return nil
}

func currentOrdinarySpecularEnvironmentState(state OrdinaryLightingState) error {
	if err := currentOrdinarySpecularState(state); err != nil {
		return err
	}
	if !state.DeviceFogObserved {
		return unboundCurrentSpecular("separate ENV device fog is unobserved")
	}
	if state.DeviceFogEnabled {
		return unboundCurrentSpecular("separate ENV requires observed disabled device fog")
	}
	return nil
}

func unboundCurrentSpecular(why string) error {
	return &refusedMaterial{nap.UnsupportedCurrent{Operation: "typed ordinary Sun specular: " + why}}
}
