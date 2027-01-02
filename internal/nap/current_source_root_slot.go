// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

type currentSourceRootReference struct {
	av               *plotCurrentAV
	property         *currentPropertyLifetime
	texture          *currentSourceTexture
	pixels           *CurrentPixelData
	palette          *CurrentPixelPalette
	geometryData     *CurrentGeometryData
	particleData     CurrentParticleDataReference
	particleModifier CurrentParticleModifierReference
	particleCollider CurrentParticleColliderReference
	rangeLOD         *currentRangeLODData
	collision        *currentCollisionData
	skin             *currentSkinState
	skinData         *currentSkinData
	skinPartition    *currentSkinPartition
	sequence         *currentControllerSequence
	stringPalette    *currentStringPalette
	avPalette        *currentPhysicalAVPalette
	controller       *currentTimeController
	interpolator     *currentTransformInterpolator
	point3           *currentPoint3Interpolator
	uvData           *currentUVData
	transformData    *currentTransformData
	morphData        *currentMorphData
	compactData      *currentCompactData
	compactBasis     *currentCompactBasis
	scalar           *currentScalarInterpolator
	blend            *currentBlend
	keyData          *currentKeyData
	extra            *CurrentExtraData

	legacyEmitterData *currentLegacyEmitterData
}

func (r currentSourceRootReference) isNull() bool { return r == (currentSourceRootReference{}) }
func (r currentSourceRootReference) retain() error {
	switch {
	case r.av != nil:
		return retainCurrentAV(r.av)
	case r.property != nil:
		return retainCurrentProperty(r.property)
	case r.texture != nil:
		if _, err := (CurrentSourceTextureReference{source: r.texture}).live(); err != nil {
			return err
		}

		r.texture.references++
		return nil
	case r.pixels != nil:
		return r.pixels.Retain()
	case r.palette != nil:
		return r.palette.retain()
	case r.collision != nil:
		return r.collision.retain()
	case r.rangeLOD != nil:
		return r.rangeLOD.retain()
	case r.geometryData != nil:
		return r.geometryData.Retain()
	case !r.particleData.IsNull():
		return r.particleData.Retain()
	case !r.particleModifier.IsNull():
		return r.particleModifier.Retain()
	case !r.particleCollider.IsNull():
		return r.particleCollider.Retain()
	case r.skin != nil:
		return (CurrentSkinReference{state: r.skin}).Retain()
	case r.skinData != nil:
		return r.skinData.current.retain()
	case r.skinPartition != nil:
		return (CurrentSkinPartitionReference{state: r.skinPartition}).Retain()
	case r.sequence != nil:
		return r.sequence.retain()
	case r.stringPalette != nil:
		return r.stringPalette.retain()
	case r.avPalette != nil:
		return r.avPalette.retain()
	case r.controller != nil:
		return r.controller.retain()
	case r.interpolator != nil:
		return r.interpolator.retain()
	case r.point3 != nil:
		return r.point3.retain()
	case r.morphData != nil:
		return r.morphData.retain()
	case r.uvData != nil:
		return r.uvData.retain()
	case r.transformData != nil:
		return r.transformData.retain()
	case r.compactData != nil:
		return r.compactData.retain()
	case r.compactBasis != nil:
		return r.compactBasis.retain()
	case r.scalar != nil:
		return r.scalar.retain()
	case r.blend != nil:
		return r.blend.retain()
	case r.keyData != nil:
		return r.keyData.retain()
	case r.legacyEmitterData != nil:
		return r.legacyEmitterData.retain()
	case r.extra != nil:
		return retainCurrentExtra(r.extra)
	default:
		return nil
	}
}
func (r currentSourceRootReference) release() error {
	switch {
	case r.av != nil:
		return releaseCurrentAV(r.av)
	case r.property != nil:
		return releaseCurrentProperty(r.property)
	case r.texture != nil:
		return r.texture.release()
	case r.pixels != nil:
		return r.pixels.Release()
	case r.palette != nil:
		return r.palette.release()
	case r.collision != nil:
		return r.collision.release()
	case r.rangeLOD != nil:
		return r.rangeLOD.release()
	case r.geometryData != nil:
		return r.geometryData.Release()
	case !r.particleData.IsNull():
		return r.particleData.Release()
	case !r.particleModifier.IsNull():
		return r.particleModifier.Release()
	case !r.particleCollider.IsNull():
		return r.particleCollider.Release()
	case r.skin != nil:
		return (CurrentSkinReference{state: r.skin}).Release()
	case r.skinData != nil:
		return r.skinData.release()
	case r.skinPartition != nil:
		return (CurrentSkinPartitionReference{state: r.skinPartition}).Release()
	case r.sequence != nil:
		return r.sequence.release()
	case r.stringPalette != nil:
		return r.stringPalette.release()
	case r.avPalette != nil:
		return r.avPalette.release()
	case r.controller != nil:
		return r.controller.release()
	case r.interpolator != nil:
		return r.interpolator.release()
	case r.point3 != nil:
		return r.point3.release()
	case r.morphData != nil:
		return r.morphData.release()
	case r.uvData != nil:
		return r.uvData.release()
	case r.transformData != nil:
		return r.transformData.release()
	case r.compactData != nil:
		return r.compactData.release()
	case r.compactBasis != nil:
		return r.compactBasis.release()
	case r.scalar != nil:
		return r.scalar.release()
	case r.blend != nil:
		return r.blend.release()
	case r.keyData != nil:
		return r.keyData.release()
	case r.legacyEmitterData != nil:
		return r.legacyEmitterData.release()
	case r.extra != nil:
		return releaseCurrentExtra(r.extra)
	default:
		return nil
	}
}

func (s *currentSourceStream) sourceRootReference(index int, record int32) (currentSourceRootReference, error) {
	if record == -1 {
		return currentSourceRootReference{}, nil
	}
	if record < 0 || int(record) >= len(s.records) {
		return currentSourceRootReference{}, fmt.Errorf("SOURCE footer slot %d has invalid record %d", index, record)
	}
	entry := &s.records[record]
	switch {
	case entry.av != nil:
		if !entry.avOwned {
			return currentSourceRootReference{}, errors.New("SOURCE footer read an unowned AV record")
		}
		return currentSourceRootReference{av: entry.av}, nil
	case entry.property != nil:
		return currentSourceRootReference{property: entry.property}, nil
	case entry.texture != nil:

		return currentSourceRootReference{texture: entry.texture}, nil
	case entry.pixels != nil:
		return currentSourceRootReference{pixels: entry.pixels}, nil
	case entry.palette != nil:
		return currentSourceRootReference{palette: entry.palette}, nil
	case entry.collision != nil:
		return currentSourceRootReference{collision: entry.collision}, nil
	case entry.rangeLOD != nil:
		return currentSourceRootReference{rangeLOD: entry.rangeLOD}, nil
	case entry.geometryData != nil:
		return currentSourceRootReference{geometryData: entry.geometryData}, nil
	case !entry.particleData.IsNull():
		return currentSourceRootReference{particleData: entry.particleData}, nil
	case !entry.particleModifier.IsNull():
		return currentSourceRootReference{particleModifier: entry.particleModifier}, nil
	case !entry.particleCollider.IsNull():
		return currentSourceRootReference{particleCollider: entry.particleCollider}, nil
	case entry.skin != nil:
		return currentSourceRootReference{skin: entry.skin}, nil
	case entry.skinData != nil:
		return currentSourceRootReference{skinData: entry.skinData}, nil
	case entry.skinPartition != nil:
		return currentSourceRootReference{skinPartition: entry.skinPartition}, nil
	case entry.sequence != nil:
		return currentSourceRootReference{sequence: entry.sequence}, nil
	case entry.stringPalette != nil:
		return currentSourceRootReference{stringPalette: entry.stringPalette}, nil
	case entry.avPalette != nil:
		return currentSourceRootReference{avPalette: entry.avPalette}, nil
	case entry.controller != nil:
		return currentSourceRootReference{controller: entry.controller}, nil
	case entry.interpolator != nil:
		return currentSourceRootReference{interpolator: entry.interpolator}, nil
	case entry.point3 != nil:
		return currentSourceRootReference{point3: entry.point3}, nil
	case entry.morphData != nil:
		return currentSourceRootReference{morphData: entry.morphData}, nil
	case entry.uvData != nil:
		return currentSourceRootReference{uvData: entry.uvData}, nil
	case entry.transformData != nil:
		return currentSourceRootReference{transformData: entry.transformData}, nil
	case entry.compactData != nil:
		return currentSourceRootReference{compactData: entry.compactData}, nil
	case entry.compactBasis != nil:
		return currentSourceRootReference{compactBasis: entry.compactBasis}, nil
	case entry.scalar != nil:
		return currentSourceRootReference{scalar: entry.scalar}, nil
	case entry.blend != nil:
		return currentSourceRootReference{blend: entry.blend}, nil
	case entry.keyData != nil:
		return currentSourceRootReference{keyData: entry.keyData}, nil
	case entry.legacyEmitterData != nil:
		return currentSourceRootReference{legacyEmitterData: entry.legacyEmitterData}, nil
	case entry.extra != nil:
		return currentSourceRootReference{extra: entry.extra}, nil
	default:
		return currentSourceRootReference{}, unsupportedCurrent("SOURCE footer slot %d requires the actual non-AV %s owner", index, entry.kind)
	}
}

type currentSourceRootSlot struct {
	value         currentSourceRootReference
	pendingRetain bool
}

func (s *currentSourceRootSlot) Borrow() CurrentAVReference {
	if s == nil {
		return CurrentAVReference{}
	}
	return CurrentAVReference{node: s.value.av}
}
func (s *currentSourceRootSlot) Set(value currentSourceRootReference) error {
	if s == nil {
		return errors.New("nil SOURCE footer owner slot")
	}
	return s.value.assign(value, &s.pendingRetain, func(v currentSourceRootReference) { s.value = v })
}

func (old currentSourceRootReference) assign(value currentSourceRootReference, pending *bool, store func(currentSourceRootReference)) error {
	if *pending {
		if err := old.retain(); err != nil {
			return err
		}
		*pending = false
	}
	if old == value {
		return nil
	}

	if err := old.release(); err != nil {
		return err
	}
	store(value)
	if !value.isNull() {
		*pending = true
		if err := value.retain(); err != nil {
			return err
		}
		*pending = false
	}
	return nil
}

func (s *currentSourceRootSlot) Clear() error { return s.Set(currentSourceRootReference{}) }

func (s *currentSourceRootSlot) releaseMember() error {
	return s.value.releaseMember(&s.pendingRetain)
}

func (r currentSourceRootReference) releaseMember(pending *bool) error {
	if *pending {
		if err := r.retain(); err != nil {
			return err
		}
		*pending = false
	}
	return r.release()
}
