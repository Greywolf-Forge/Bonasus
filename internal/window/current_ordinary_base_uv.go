//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
)

func currentImmutableOrdinaryBaseCandidate(inputs currentRigidDrawOperands, sh *nap.RestShape) bool {
	switch row := inputs.(type) {
	case *nap.CurrentRigidDrawObservation:
		if row == nil || row.IsCommonContour() || row.IsPlotContour() || row.IsProjectedCommonContour() {
			return false
		}
	case *nap.CurrentGeneratedGeometryDrawObservation:
		if row == nil {
			return false
		}
	default:
		return false
	}
	return ordinarySingleBaseCandidate(sh)
}

func ordinarySingleBaseCandidate(sh *nap.RestShape) bool {
	if sh == nil || !currentDefaultMaterial(sh) || sh.Bones != 0 || sh.SkinIssue != "" {
		return false
	}
	return currentSingleBaseReader(sh)
}

type currentImmutableOrdinaryBaseOperands interface {
	GeometryBorrow() nap.CurrentGeometryDrawBorrow
	DataBorrow() (nap.CurrentGeometryDataDrawBorrow, error)
	Occurrence() nap.CurrentDrawObject
}

func currentSingleBaseReader(sh *nap.RestShape) bool {
	if sh.Texturing != nil {
		for slot, descriptor := range sh.Texturing.Textures {
			if slot != 0 && descriptor.Enabled {
				return false
			}
		}
	}
	return true
}

func currentImmutableOrdinaryBaseShader(sh *nap.RestShape, part *spatialPart, fw, fh int) (string, int, error) {
	return currentImmutableOrdinaryBaseShaderWithSampler(sh, part, fw, fh, nil)
}

func currentImmutableOrdinaryBaseShaderWithSampler(sh *nap.RestShape, part *spatialPart, fw, fh int, sampler *CurrentOrdinarySampler) (string, int, error) {
	return currentImmutableOrdinaryBaseShaderWithLightless(sh, part, fw, fh, sampler, currentRigidLightlessObservation{})
}

func currentImmutableOrdinaryBaseShaderWithLightless(sh *nap.RestShape, part *spatialPart, fw, fh int, sampler *CurrentOrdinarySampler, lightless currentRigidLightlessObservation) (string, int, error) {
	return (*shaderTextCache)(nil).immutableOrdinaryBaseShader(sh, part, fw, fh, sampler, currentOrdinaryEmission{empty: lightless}, currentLight0ColorPolicy{})
}

func currentImmutableOrdinaryBaseShaderWithLight0Color(sh *nap.RestShape, part *spatialPart, fw, fh int, sampler *CurrentOrdinarySampler, policy currentLight0ColorPolicy) (string, int, error) {
	if !policy.valid || sh == nil || sh.Texturing == nil || sh.Texturing.ApplyMode != 2 {
		return "", -1, &nap.UnsupportedCurrent{Operation: "immutable LIGHT0/COLOR0 BASE requires its admitted policy and MODULATE"}
	}
	return (*shaderTextCache)(nil).immutableOrdinaryBaseShader(sh, part, fw, fh, sampler, currentOrdinaryEmission{}, policy)
}

func (cache *shaderTextCache) immutableOrdinaryBaseShader(sh *nap.RestShape, part *spatialPart, fw, fh int, sampler *CurrentOrdinarySampler, emission currentOrdinaryEmission, light0Color currentLight0ColorPolicy) (string, int, error) {
	if sh == nil || part == nil || sh.SkinIssue != "" || !currentSingleBaseReader(sh) ||
		part.currentLight != nil || part.currentDecals != nil || part.currentEnvironment != nil || part.currentProgram != nil {
		return "", -1, &nap.UnsupportedCurrent{Operation: "immutable ordinary BASE requires its single physical reader and fresh prepared material"}
	}
	slot := ordinaryBaseSlot(sh)
	code, selected, err := currentRigidShaderWithReader(sh, part, fw, fh, &currentRigidSurfaceReader{compiler: cache, slot: slot, retainedUV: true, sampler: sampler, emission: emission, light0Color: light0Color})
	if err != nil {
		return "", selected, err
	}
	if selected >= 0 {

		part.mapping = retainedOrdinaryBaseUV(sh, selected)
	}
	return code, selected, nil
}

func retainedOrdinaryBaseUV(sh *nap.RestShape, slot int) *spatialUV {
	return &spatialUV{slot: slot, retained: true, inputUVSet: sh.Texturing.Textures[slot].UVSet, inputUVKnown: true}
}

func currentImmutableOrdinaryBaseTexture(pool *GeometryResidency, sh *nap.RestShape, slot int) (cachedTexture, error) {
	return currentImmutableOrdinaryBaseTextureBinding(pool, sh, slot, nil)
}

func currentImmutableOrdinaryBaseTextureBinding(pool *GeometryResidency, sh *nap.RestShape, slot int, binding *UnitOrdinaryTextureBinding) (cachedTexture, error) {
	if slot < 0 {
		return cachedTexture{}, nil
	}
	if pool == nil || sh == nil || sh.Texturing == nil || slot != 0 ||
		len(sh.Texturing.Textures) == 0 || !sh.Texturing.Textures[0].Enabled {
		return cachedTexture{}, errors.New("immutable ordinary BASE lost its selected physical Map0")
	}
	source, known, err := sh.Texturing.Textures[0].ObserveCurrentSourceTexture()
	if err != nil {
		return cachedTexture{}, err
	}
	if !known || source == nil {
		return cachedTexture{}, &nap.UnsupportedCurrent{Operation: "immutable ordinary BASE lacks its non-NULL physical SourceTexture observation"}
	}
	resident, err := pool.currentSourceTextureLease(source)
	if err != nil {
		return cachedTexture{}, err
	}
	value, err := currentResidentSourceTextureValue(resident)
	if err != nil {
		return cachedTexture{}, err
	}
	if binding != nil {
		*binding = captureCurrentOrdinaryTextureBinding(source, resident, sh.Texturing.Textures[slot], slot)
	}
	return value, nil
}

func currentImmutableOrdinaryBaseSameNativeInputs(part, prepared *spatialPart) bool {
	if part.currentSampler != prepared.currentSampler {
		return false
	}

	if (part.colors == nil) != (prepared.colors == nil) {
		return false
	}
	if (part.currentLight == nil) != (prepared.currentLight == nil) {
		return false
	}
	if part.currentLight != nil &&
		(part.currentLight.vertexDiffuse != prepared.currentLight.vertexDiffuse ||
			part.currentLight.specularProgram != prepared.currentLight.specularProgram) {
		return false
	}
	previous, next := part.mapping, prepared.mapping
	if previous == nil || next == nil {
		return previous == nil && next == nil
	}
	return previous.inputUVKnown && next.inputUVKnown &&
		previous.slot == next.slot && previous.inputUVSet == next.inputUVSet
}

func ordinaryBaseSlot(sh *nap.RestShape) int {
	slot := -1
	if sh.Texturing != nil && len(sh.Texturing.Textures) != 0 && sh.Texturing.Textures[0].Enabled {
		slot = 0
	}
	return slot
}

func plotRigidTextureReader(sh *nap.RestShape) (int, error) {
	if !ordinarySingleBaseCandidate(sh) {
		return -1, nil
	}
	slot := ordinaryBaseSlot(sh)
	if slot < 0 || !sh.Texturing.Textures[slot].HasTransform {
		return -1, nil
	}

	if sh.Texturing.ApplyMode != 0 && !currentRigidSpecularQualified(sh) {
		return -1, nil
	}
	return slot, nil
}
