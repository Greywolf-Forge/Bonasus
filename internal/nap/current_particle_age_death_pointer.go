// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

type CurrentAgeDeathSpawnReference struct{ object any }

func (r CurrentAgeDeathSpawnReference) IsNull() bool { return r.object == nil }

func (r CurrentParticleModifierReference) AgeDeathSpawnReference() CurrentAgeDeathSpawnReference {
	if r.IsNull() {
		return CurrentAgeDeathSpawnReference{}
	}
	return CurrentAgeDeathSpawnReference{object: r.object}
}

func (v CurrentSourceView) AgeDeathSpawnReference(record int) (CurrentAgeDeathSpawnReference, error) {
	if v.stream == nil || v.stream.closed {
		return CurrentAgeDeathSpawnReference{}, errors.New("AgeDeath raw Link requires its active SOURCE table")
	}
	if record == -1 {
		return CurrentAgeDeathSpawnReference{}, nil
	}
	if record < 0 || record >= len(v.stream.records) {
		return CurrentAgeDeathSpawnReference{}, fmt.Errorf("AgeDeath raw Link has invalid record %d", record)
	}
	r := &v.stream.records[record]
	var object any
	switch {
	case r.av != nil:
		object = r.av
	case !r.particleModifier.IsNull():
		object = r.particleModifier.object
	case !r.particleCollider.IsNull():
		object = r.particleCollider.object
	case !r.particleData.IsNull():
		object = r.particleData.object
	case r.skin != nil:
		object = r.skin
	case r.skinData != nil:
		object = r.skinData
	case r.skinPartition != nil:
		object = r.skinPartition
	case r.geometryData != nil:
		object = r.geometryData
	case r.rangeLOD != nil:
		object = r.rangeLOD
	case r.scalar != nil:
		object = r.scalar
	case r.keyData != nil:
		object = r.keyData
	case r.controller != nil:
		object = r.controller
	case r.interpolator != nil:
		object = r.interpolator
	case r.point3 != nil:
		object = r.point3
	case r.uvData != nil:
		object = r.uvData
	case r.transformData != nil:
		object = r.transformData
	case r.morphData != nil:
		object = r.morphData
	case r.compactData != nil:
		object = r.compactData
	case r.compactBasis != nil:
		object = r.compactBasis
	case r.sequence != nil:
		object = r.sequence
	case r.stringPalette != nil:
		object = r.stringPalette
	case r.avPalette != nil:
		object = r.avPalette
	case r.texture != nil:
		object = r.texture
	case r.pixels != nil:
		object = r.pixels
	case r.extra != nil:
		object = r.extra
	case r.palette != nil:
		object = r.palette
	case r.property != nil:
		object = r.property
	case r.legacyEmitterData != nil:
		object = r.legacyEmitterData
	default:
		return CurrentAgeDeathSpawnReference{}, unsupportedCurrent("AgeDeath raw Link record %d has no actual factory allocation", record)
	}
	return CurrentAgeDeathSpawnReference{object: object}, nil
}

func (p CurrentNativeParticleColliderProcess) LookupAgeDeathSpawn(old CurrentAgeDeathSpawnReference) (CurrentAgeDeathSpawnReference, bool, error) {
	if p.context == nil || old.IsNull() {
		return CurrentAgeDeathSpawnReference{}, false, errors.New("AgeDeath native raw lookup lacks its source pointer/context")
	}
	modifier, ok := old.object.(*currentParticleModifierLifetime)
	if !ok {
		return CurrentAgeDeathSpawnReference{}, false, unsupportedCurrent("AgeDeath native raw lookup outside the qualified actual Modifier domain")
	}
	fresh, hit, err := p.LookupModifier(CurrentParticleModifierReference{object: modifier})
	if err != nil {
		return CurrentAgeDeathSpawnReference{}, hit, err
	}
	return fresh.AgeDeathSpawnReference(), hit, nil
}
