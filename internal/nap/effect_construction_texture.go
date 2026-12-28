// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
)

type CurrentTextureEffectState struct {
	Value                 NIFTextureEffect
	TextureRecord         int32
	State, Revision       uint32
	DerivedProjection     [9]float32
	DerivedTranslation    NIFVec3
	DerivedPlaneNormal    NIFVec3
	DerivedPlaneConstant  float32
	DerivedObserved       bool
	RevisionObserved      bool
	SourceTexture         *CurrentSourceTextureObservation
	SourceTextureObserved bool
}

type currentTextureEffect struct {
	projection, derivedProjection             [9]float32
	translation, derivedTranslation           NIFVec3
	planeNormal, derivedPlaneNormal           NIFVec3
	planeConstant, derivedPlaneConstant       float32
	filter, clamp, kind, generation, revision uint32
	textureRecord                             int32
	clip, derivedObserved, revisionObserved   bool
	sourceTexture                             CurrentSourceTextureSlot
	sourceTextureObservation                  *CurrentSourceTextureObservation
	sourceTextureObserved                     bool
}

func newCurrentTextureEffect(profile EffectConstructionProfile) *currentTextureEffect {

	return &currentTextureEffect{
		projection: profile.TextureMatrix, derivedProjection: profile.TextureMatrix,
		planeNormal: profile.PlaneNormal, derivedPlaneNormal: profile.PlaneNormal,
		clamp: 3, textureRecord: -1, revision: 1,
		derivedObserved: true, revisionObserved: true, sourceTextureObserved: true,
	}
}

func validateCurrentTextureEffectSource(record *NIFRecordRange, records []NIFRecordRange) error {
	if record == nil || record.Type != "NiTextureEffect" || record.Environment == nil {
		return errors.New("invalid CURRENT texture effect payload")
	}
	texture := recordLink(*record, "texture")
	if texture < -1 || texture >= int32(len(records)) {
		return errors.New("invalid CURRENT texture effect reference")
	}
	if texture >= 0 && records[texture].Type != "NiSourceTexture" {
		return unsupportedCurrent("CURRENT texture effect link requires its typed texture owner")
	}

	return nil
}

func (t *currentTextureEffect) loadBinary(record *NIFRecordRange) {

	v := record.Environment
	t.projection, t.translation = v.Projection, v.Translation
	t.planeNormal, t.planeConstant = v.PlaneNormal, v.PlaneConstant
	t.filter, t.clamp, t.kind, t.generation = v.Filter, v.Clamp, v.Type, v.Generation
	t.clip, t.textureRecord = v.Clip, recordLink(*record, "texture")
	t.sourceTextureObserved = t.textureRecord == -1
}

func (t *currentTextureEffect) sourceValue(enabled bool) NIFTextureEffect {
	v := NIFTextureEffect{Enabled: enabled, Clip: t.clip, Filter: t.filter, Clamp: t.clamp,
		Type: t.kind, Generation: t.generation, Projection: t.projection,
		Translation: t.translation, PlaneNormal: t.planeNormal, PlaneConstant: t.planeConstant}
	if t.clip {
		v.ClipValue = 1
	}
	return v
}

func (s *CurrentTree) CurrentTextureEffect(object int) (CurrentTextureEffectState, error) {
	if s == nil || !s.valid(object) || !s.nodes[object].textureEffect() || s.nodes[object].texture == nil {
		return CurrentTextureEffectState{}, errors.New("invalid retained CURRENT texture effect")
	}
	n := s.nodes[object]
	return n.texture.observeState(n, new(currentSourceTextureMemo))
}

func (t *currentTextureEffect) cloneNative(fresh *currentTextureEffect) (*currentTextureEffect, error) {

	copy := *fresh

	copy.revision, copy.revisionObserved = t.revision, t.revisionObserved
	if !t.sourceTextureObserved {
		return &copy, unsupportedCurrent("native TextureEffect copy requires observed source texture at +13C")
	}
	if t.sourceTextureObservation != nil {
		return &copy, unsupportedCurrent("native TextureEffect copy requires a live source texture, not an observation")
	}
	if err := copy.sourceTexture.Set(t.sourceTexture.Borrow()); err != nil {
		return &copy, err
	}
	retained := copy.sourceTexture
	copy = *t
	copy.sourceTexture = retained
	copy.sourceTextureObservation = nil

	copy.derivedProjection, copy.derivedTranslation = fresh.derivedProjection, fresh.derivedTranslation
	return &copy, nil
}

func (t *currentTextureEffect) updateDerived(world NIFTransformRaw) {

	result := currentTextureWorld(t.sourceValue(false), world, t.revision)
	switch t.generation {
	case 2:

		t.derivedTranslation.Y = result.translation.Y
		t.derivedTranslation.X = result.translation.X
		t.derivedTranslation.Z = result.translation.Z
		for column := 0; column < 3; column++ {
			t.derivedProjection[6+column] = result.projection[6+column]
			t.derivedProjection[column] = result.projection[column]
			t.derivedProjection[3+column] = result.projection[3+column]
		}
	case 3, 4:

		t.derivedTranslation.Z = result.translation.Z
		t.derivedTranslation.Y = result.translation.Y
		t.derivedTranslation.X = result.translation.X
		t.derivedProjection = result.projection
	default:

		t.derivedProjection = result.projection
		t.derivedTranslation = result.translation
	}

	t.revision = result.revision
	t.derivedPlaneNormal = result.planeNormal
	t.derivedPlaneConstant = result.planeConstant
	t.derivedObserved = true

}
