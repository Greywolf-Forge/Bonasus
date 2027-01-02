// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
)

func (e *ParticleInstance) currentSystemUpdateState(target nap.CurrentAVReference) (*particleSystemState, int32, error) {
	if e == nil || e.currentImport == nil || e.currentImport.Runtime() != e || e.source == nil || e.source.Walk == nil {
		return nil, -1, errors.New("Particle System call lacks its actual CURRENT runtime")
	}
	occurrence, err := currentOwnedParticleOccurrence(e, target)
	if err != nil {
		return nil, -1, err
	}
	index, exists := e.byOccurrence[occurrence]
	if !exists || index < 0 || index >= len(e.systemStates) || index >= len(e.source.Systems) {
		return nil, -1, errors.New("Particle System call lacks its reached physical occurrence")
	}
	record := int32(e.source.Systems[index].System)
	if record < 0 || int(record) >= len(e.source.Walk.Records) {
		return nil, -1, errors.New("Particle System call lost its current record identity")
	}
	kind := e.source.Walk.Records[record].Type
	if kind != "NiParticleSystem" && kind != "NiMeshParticleSystem" {
		return nil, -1, errors.New("Particle System call requires its concrete modern receiver")
	}
	state := &e.systemStates[index]
	if state.mapRetired || state.modifierRetireIndex != 0 {
		return nil, -1, errors.New("Particle System call reached a retiring receiver")
	}
	return state, record, nil
}

func (e *ParticleInstance) RequestCurrentParticleSystemReset(target nap.CurrentAVReference) error {
	state, _, err := e.currentSystemUpdateState(target)
	if err != nil {
		return err
	}
	state.resetRequested = 1
	return nil
}

func (e *ParticleInstance) UpdateCurrentParticleSystem(target nap.CurrentAVReference, at float32) error {
	return e.updateParticleSystem(particleSystemReceiver{instance: e, target: target}, at)
}

func (e *ParticleInstance) updateParticleSystem(receiver particleSystemReceiver, at float32) error {
	state, record, err := receiver.state()
	if err != nil {
		return err
	}
	captured, err := receiver.captureData(state)
	if err != nil {
		return err
	}
	data, err := captured.borrow()
	if err != nil {
		return err
	}
	if err := data.Publish(); err != nil {
		return err
	}

	current, _, err := receiver.state()
	if err != nil {
		return err
	}
	if current != state {
		return errors.New("particle update: system was lost after publication")
	}
	reset := state.resetRequested != 0 || state.previous > at
	if reset {
		if err := e.resetParticleSystem(receiver); err != nil {
			return err
		}

		current, _, err = receiver.state()
		if err != nil {
			return err
		}
		if current != state {
			return errors.New("particle update: system was lost after reset")
		}
		state.resetRequested = 0
	}
	if state.previous == -math.MaxFloat32 {
		if !reset && data.Active > 0 && int(data.Active) <= len(data.Descriptions) {
			e.currentImport.AlignInitialParticleTime(record, data.Source, data.Descriptions[:data.Active], at)
		}
		state.previous = at
	}
	names := e.modifierLinks.names[record]
	if names == nil {
		return errors.New("particle update: no modifier list")
	}
	list := names.list
	for cursor := 0; cursor < len(list); {
		modifier := list[cursor]
		physical, kind, err := receiver.modifier(modifier, "particle update: update modifiers")
		if err != nil {
			return err
		}
		active, err := e.GetCurrentParticleModifierActive(modifier)
		if err != nil {
			return err
		}
		next := cursor + 1
		if active != 0 {
			if err := receiver.updateModifier(modifier, physical, kind, captured, at); err != nil {
				return err
			}
		}
		if next < len(list) && (state.mapRetired || state.modifierRetireIndex != 0) {
			return errors.New("particle update: next modifier was retired before update resumed")
		}
		cursor = next
	}

	if err := captured.maskConsistency(0xffff, 7); err != nil {
		return err
	}
	current, _, err = receiver.state()
	if err != nil {
		return err
	}
	if current != state {
		return errors.New("particle update: system was lost before the final time update")
	}
	state.previous = at
	return nil
}

func (e *ParticleInstance) updateCurrentParticleModifier(record int32, physical nap.CurrentParticleModifierReference, data nap.CurrentParticleDataReference, at float32) error {
	switch physical.Type() {

	case "NiPSysSpawnModifier":
		return nil
	case "NiPSysBoxEmitter":
		return nil
	case "NiPSysMeshEmitter":
		return nil
	case "NiPSysSphereEmitter":
		return nil
	case "NiPSysCylinderEmitter":
		return nil
	case "NiPSysMeshUpdateModifier":
		return e.updateCurrentMeshUpdate(record, data, at)
	case "NiPSysGrowFadeModifier":
		return e.updateCurrentGrowFade(record, data, at)
	case "NiPSysAgeDeathModifier":
		return e.updateCurrentAgeDeath(record, data, at)
	case "NiPSysPositionModifier":
		return updateCurrentParticlePosition(data, at)
	case "NiPSysGravityModifier":
		return e.updateCurrentGravity(record, data, at)
	case "NiPSysColorModifier":
		return e.updateCurrentColor(record, data, at)
	case "NiPSysDragModifier":
		return e.updateCurrentDrag(record, data, at)
	case "NiPSysRotationModifier":
		return updateCurrentParticleRotation(data, at, e.process)
	case "NiPSysBoundUpdateModifier":
		return e.updateCurrentBound(record, data, at)
	case "NiPSysColliderManager":
		return e.updateCurrentColliderManagerCaptured(record, data, at)
	default:
		return nap.CurrentParticleModifierUpdateUnavailable(record, physical.Type())
	}
}
