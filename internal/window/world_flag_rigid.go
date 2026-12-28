//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
)

func unboundCurrentFlagRigid(detail string) error {
	return &nap.UnsupportedCurrent{Operation: "CURRENT rigid Flag: " + detail}
}

func (l *Land) bindCurrentFlagRigid(tree *nap.CurrentTree, pose *nap.Pose, shape *nap.RestShape, part *spatialPart, class int32, plotSize float32, shift vec3, prev bodyDiffuse) (cachedTexture, error) {
	if l == nil || l.units == nil || l.units.port == nil || part == nil {
		return cachedTexture{}, unboundCurrentFlagRigid("missing the existing figure/viewport owner")
	}
	if tree == nil || pose == nil || shape == nil {
		return cachedTexture{}, unboundCurrentFlagRigid("missing the exact CURRENT draw inputs")
	}
	inputs := currentRigidTreeOperands{tree: tree, pose: pose, object: int(shape.Object)}
	return l.currentDrawContext(plotSize, shift).bindWorldFlagBase(inputs, tree, shape, part, class, prev)
}

func (l *Land) bindCurrentFlagRigidOperands(inputs currentRigidDrawOperands, shape *nap.RestShape, part *spatialPart, class int32, plotSize float32, shift vec3, prev bodyDiffuse) (cachedTexture, error) {
	if l == nil || l.units == nil || l.units.port == nil || part == nil {
		return cachedTexture{}, unboundCurrentFlagRigid("missing the existing figure/viewport owner")
	}
	if inputs == nil || shape == nil {
		return cachedTexture{}, unboundCurrentFlagRigid("missing the exact CURRENT draw inputs")
	}
	return l.currentDrawContext(plotSize, shift).bindWorldFlagBase(inputs, nil, shape, part, class, prev)
}

func (c currentDrawContext) bindWorldFlagBase(inputs currentRigidDrawOperands, tree *nap.CurrentTree, shape *nap.RestShape, part *spatialPart, class int32, prev bodyDiffuse) (cachedTexture, error) {
	mode, _, err := spatialBlend(shape.Alpha)
	if err != nil {
		return cachedTexture{}, err
	}
	if part.fixed == nil && mode == "blend_mix" && !currentLight0ColorCandidate(shape) {
		return c.bindCurrentRigidProfileOperands(inputs, tree, shape, "", part, class, false, true, false, nil, nap.CurrentEffectProvenance{})
	}
	if _, err := currentFlagPhysicalBase(nil, shape); err != nil {
		return cachedTexture{}, err
	}
	if shape.Texturing.ApplyMode == 2 && shape.Raster.Vertex.Light == 0 {
		empty, err := observeCurrentRigidLightlessOperands(inputs)
		if err != nil {
			return cachedTexture{}, err
		}
		if currentLight0ColorCandidate(shape) {
			c.lightlessColor, err = prev.lightlessColor(shape, empty, c.window.OrdinaryLightingState())
		} else {
			_, err = currentRigidLightlessMaterial(shape, empty)
		}
		if err != nil {
			return cachedTexture{}, err
		}
	}
	c.unitParent = c.parent
	return c.bindFixedMaterial(inputs, shape, "", part, class, true)
}

func currentFlagRigidSource(sh *nap.RestShape) (*nap.CurrentSourceTextureObservation, error) {
	return currentFlagRigidSourceStream(nil, sh)
}

func currentFlagRigidSourceStream(skin *currentOrdinarySkinSlot, sh *nap.RestShape) (*nap.CurrentSourceTextureObservation, error) {
	base, err := currentFlagPhysicalBase(skin, sh)
	if err != nil {
		return nil, err
	}
	mode, _, err := spatialBlend(sh.Alpha)
	if err != nil {
		return nil, err
	}
	if sh.Alpha == nil || sh.Alpha.Flags&1 == 0 || mode != "blend_mix" {
		return nil, unboundCurrentFlagRigid("requires the physical SRC_ALPHA/INV_SRC_ALPHA output")
	}
	return base, nil
}

func currentFlagPhysicalBase(skin *currentOrdinarySkinSlot, sh *nap.RestShape) (*nap.CurrentSourceTextureObservation, error) {
	if sh == nil || sh.Shader != "" || (sh.Bones != 0 && !currentUnitDefaultSkinGeometry(sh, skin)) || sh.SkinIssue != "" ||
		sh.Material == nil || sh.Texturing == nil || len(sh.Texturing.Textures) == 0 {
		return nil, unboundCurrentFlagRigid("requires an unnamed rigid physical BASE and Material")
	}
	switch sh.Texturing.ApplyMode {
	case 0:
	case 2:
		mode := sh.Raster.Vertex
		if mode == nil || !((mode.Light == 0 && (mode.Vertex == 0 || mode.Vertex == 2)) ||
			(mode.Light == 1 && mode.Vertex == 0)) {
			return nil, unboundCurrentFlagRigid("MODULATE requires observed LIGHT0/MCS0 or 2, or LIGHT1/MCS0")
		}
		if sh.Specular != nil && sh.Specular.Flags&1 != 0 {
			return nil, unboundCurrentFlagRigid("enabled secondary is outside this physical BASE profile")
		}
	default:
		return nil, unboundCurrentFlagRigid("texture apply mode needs its actual material receiver")
	}
	for _, value := range []float32{sh.Material.Emissive.X, sh.Material.Emissive.Y, sh.Material.Emissive.Z, sh.Material.Alpha} {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return nil, errors.New("CURRENT Flag has a nonfinite reached Material word")
		}
	}
	if len(sh.Texturing.ShaderTextures) != 0 {
		return nil, unboundCurrentFlagRigid("shader descriptors are outside the rigid BASE profile")
	}
	for slot, descriptor := range sh.Texturing.Textures {
		if slot == 0 {
			continue
		}
		_, known, err := descriptor.ObserveCurrentSourceTexture()
		if err != nil {
			return nil, err
		}
		if descriptor.Enabled || known {
			return nil, unboundCurrentFlagRigid("another established physical Map needs its own receiver")
		}
	}
	base := sh.Texturing.Textures[0]
	if !base.Enabled || base.Filter != 2 || (base.Clamp != 0 && base.Clamp != 3) || base.UVSet != 0 {
		return nil, unboundCurrentFlagRigid("BASE requires enabled Filter2, Clamp0/3 and source UV0")
	}
	if int(base.UVSet) >= len(sh.Data.UVSets) || len(sh.Data.UVSets[base.UVSet]) != len(sh.Positions) {
		return nil, unboundCurrentFlagRigid("BASE lost its source UV topology")
	}
	source, known, err := base.ObserveCurrentSourceTexture()
	if err != nil {
		return nil, err
	}
	if !known || source == nil {
		return nil, unboundCurrentFlagRigid("BASE has no established non-NULL physical SourceTexture")
	}
	return source, nil
}

type currentRigidLightlessObservation struct{ complete bool }

func observeCurrentRigidLightless(tree *nap.CurrentTree, object int) (currentRigidLightlessObservation, error) {
	return observeCurrentRigidLightlessOperands(currentRigidTreeOperands{tree: tree, object: object})
}

func observeCurrentRigidLightlessOperands(inputs currentRigidDrawOperands) (currentRigidLightlessObservation, error) {
	if _, err := inputs.EffectState(); err != nil {
		return currentRigidLightlessObservation{}, err
	}
	lights, err := inputs.LightBindings()
	if err != nil {
		return currentRigidLightlessObservation{}, err
	}
	if len(lights) != 0 {
		return currentRigidLightlessObservation{}, &nap.UnsupportedCurrent{Operation: "CURRENT lightless material requires a complete empty physical light list"}
	}
	return currentRigidLightlessObservation{complete: true}, nil
}

func currentRigidLightlessMaterial(sh *nap.RestShape, observation currentRigidLightlessObservation) (nap.NIFVec4, error) {
	return currentRigidLightlessMaterialStream(nil, sh, observation)
}

func currentRigidLightlessMaterialStream(skin *currentOrdinarySkinSlot, sh *nap.RestShape, observation currentRigidLightlessObservation) (nap.NIFVec4, error) {
	if !observation.complete {
		return nap.NIFVec4{}, &nap.UnsupportedCurrent{Operation: "CURRENT lightless material: missing complete physical effect/list observation"}
	}
	return currentRigidEmissionMaterial(skin, sh)
}

func currentRigidEmissionMaterial(skin *currentOrdinarySkinSlot, sh *nap.RestShape) (nap.NIFVec4, error) {
	refuse := func(detail string) (nap.NIFVec4, error) {
		return nap.NIFVec4{}, &nap.UnsupportedCurrent{Operation: "CURRENT lightless material: " + detail}
	}
	if sh == nil || sh.Shader != "" || (sh.Bones != 0 && !currentUnitDefaultSkinGeometry(sh, skin)) || sh.SkinIssue != "" || sh.Material == nil {
		return refuse("requires unnamed static geometry and actual Material")
	}
	mode := sh.Raster.Vertex
	if mode == nil || !((mode.Light == 0 && (mode.Vertex == 0 || mode.Vertex == 2)) ||
		(mode.Light == 1 && mode.Vertex == 0)) {
		return refuse("missing observed lighting-enabled source program")
	}
	if sh.Data.HasVertexColors || len(sh.Data.VertexColors) != 0 || sh.Data.AdditionalGeometryData != -1 {
		return refuse("both declaration colors must be absent; present or additional streams need actual MCS history")
	}
	if sh.Specular != nil && sh.Specular.Flags&1 != 0 {
		return refuse("enabled secondary is outside this complete lightless result")
	}
	m := sh.Material
	value := nap.NIFVec4{X: m.Emissive.X, Y: m.Emissive.Y, Z: m.Emissive.Z, W: m.Alpha}

	for _, word := range []float32{value.X, value.Y, value.Z, value.W,
		m.Ambient.X, m.Ambient.Y, m.Ambient.Z, m.Diffuse.X, m.Diffuse.Y, m.Diffuse.Z} {
		if math.IsNaN(float64(word)) || math.IsInf(float64(word), 0) {
			return nap.NIFVec4{}, errors.New("CURRENT lightless Material has a nonfinite reached word")
		}
	}
	return value, nil
}

func currentFlagRigidShader(sh *nap.RestShape, part *spatialPart, fw, fh int, lightless currentRigidLightlessObservation) (string, int, error) {
	return (*shaderTextCache)(nil).currentFlagRigidShaderStream(nil, sh, part, fw, fh, lightless)
}

func (cache *shaderTextCache) currentFlagRigidShaderStream(skin *currentOrdinarySkinSlot, sh *nap.RestShape, part *spatialPart, fw, fh int, lightless currentRigidLightlessObservation) (string, int, error) {
	replace := sh.Texturing.ApplyMode == 0
	if !replace {
		if _, err := currentRigidLightlessMaterialStream(skin, sh, lightless); err != nil {
			return "", 0, err
		}
	}
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return "", 0, err
	}

	base := sh.Texturing.Textures[0]
	if int(base.UVSet) >= len(sh.Data.UVSets) {
		return "", 0, errors.New("unsupported texture mapping")
	}
	if base.HasTransform {
		if _, _, err := uvRows(base.Transform); err != nil {
			return "", 0, err
		}
	}
	key := shaderTextKey{stage: unlitText, source: raster, fw: fw, fh: fh, base: replace,
		filter: base.Filter, clamp: base.Clamp}
	if sh.Alpha != nil {
		key.flags, key.threshold = sh.Alpha.Flags, sh.Alpha.Threshold
	} else {

		cache = nil
	}
	code, err := cache.emit(key, func() (string, error) {
		raw, _, err := spatialSurfaceShaderReader(sh, [3]float32{}, raster, spatialCurrentPrimary, false, 0, false)
		if err != nil {
			return "", err
		}
		primary := "current_primary0=vec4(1.0);"
		uniforms := "varying vec4 current_primary0;"
		if !replace {
			uniforms += "uniform vec3 current_emissive;"
			primary = "current_primary0=vec4(clamp(current_emissive,vec3(0.0),vec3(1.0)),clamp(opacity,0.0,1.0));"
		}
		emitted := emitMapSpatialMaterial(raw, fw, fh, false, false, false, uniforms, primary, false)
		return currentOrdinaryEnvironmentBaseOutput(emitted, nil)
	})
	return code, 0, err
}
