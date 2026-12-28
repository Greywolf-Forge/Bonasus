// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

func (e *ParticleInstance) initializeCurrentParticle(target particleMeshRef, slot uint16, activeProcess *ParticleProcess) error {
	return e.initializeCurrentParticleWithDraws(target, slot, particleInitialization{ParticleProcess: activeProcess})
}

func (e *ParticleInstance) initializeCurrentParticleWithDraws(target particleMeshRef, slot uint16, activeProcess particleInitialization) error {
	if e == nil || e.currentImport == nil || e.currentImport.Runtime() != e || e.source == nil || e.source.Walk == nil {
		return errors.New("particle initialization: system is missing")
	}

	if e.modifierLinks.physical == nil || e.modifierLinks.payloads == nil {
		return errors.New("particle initialization: constructor context is missing")
	}
	if !target.present {
		return errors.New("particle initialization: target is null")
	}
	index, exists := e.byOccurrence[target.occurrence]
	if !exists || index < 0 || index >= len(e.systemStates) || index >= len(e.source.Systems) {
		return errors.New("particle initialization: state is unavailable")
	}
	record := int(e.source.Systems[index].System)
	if record < 0 || record >= len(e.source.Walk.Records) {
		return errors.New("particle initialization: system record namespace was lost")
	}
	kind := e.source.Walk.Records[record].Type
	if kind != "NiParticleSystem" && kind != "NiMeshParticleSystem" {
		return errors.New("particle initialization: expected a modern particle system")
	}
	occurrence, err := e.currentImport.RecordOccurrence(record)
	if err != nil {
		return err
	}
	if occurrence != target.occurrence {
		return errors.New("particle initialization: system instance belongs to a different namespace")
	}
	if _, err := e.currentImport.AVReference(target.occurrence); err != nil {
		return err
	}
	state := &e.systemStates[index]
	if state.mapRetired || state.modifierRetireIndex != 0 {
		return errors.New("particle initialization: modifier list is being retired")
	}
	return e.initializeParticleList(particleSystemReceiver{instance: e}, state, int32(record), slot, activeProcess)
}

func (e *ParticleInstance) initializeParticleList(receiver particleSystemReceiver, state *particleSystemState, record int32, slot uint16, activeProcess particleInitialization) error {
	names := e.modifierLinks.names[record]
	if names == nil {
		return errors.New("particle initialization: modifier list is missing")
	}
	list := names.list
	data, err := receiver.captureData(state)
	if err != nil {
		return err
	}
	for at := 0; at < len(list); {
		record := list[at]
		next := at + 1
		if err := receiver.initializeModifier(record, data, slot, activeProcess); err != nil {
			return err
		}

		if next < len(list) && (state.mapRetired || state.modifierRetireIndex != 0) {
			return errors.New("particle initialization: next modifier was retired before resume")
		}
		at = next
	}
	return nil
}

func (e *ParticleInstance) initializeCurrentParticleModifier(record int32, data nap.CurrentParticleDataReference, slot uint16, activeProcess *ParticleProcess) error {
	return e.initializeCurrentParticleModifierWithDraws(record, data, slot, particleInitialization{ParticleProcess: activeProcess})
}

func (e *ParticleInstance) initializeCurrentParticleModifierWithDraws(record int32, data nap.CurrentParticleDataReference, slot uint16, activeProcess particleInitialization) error {
	physical, exists := e.modifierLinks.physical[record]
	if !exists || physical.IsNull() {
		return fmt.Errorf("particle initialization: modifier %d is missing", record)
	}
	payload := e.modifierLinks.payloads[record]
	if payload == nil || payload.instance != e || payload.record != record || payload.nameFreed {
		return fmt.Errorf("particle initialization: modifier %d has no live data", record)
	}
	count, err := physical.ReferenceCount()
	if err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("particle initialization: modifier %d is retired", record)
	}
	return e.initializeParticleModifierKind(record, physical.Type(), particleDataOperand{physical: data}, slot, activeProcess)
}

func (e *ParticleInstance) initializeParticleModifierKind(record int32, kind string, data particleDataOperand, slot uint16, activeProcess particleInitialization) error {
	switch kind {
	case "NiPSysRotationModifier":
		return e.initializeRotationOperand(record, data, slot, activeProcess)
	case "NiPSysMeshUpdateModifier":
		if data.values != nil {
			return &nap.UnsupportedCurrent{Operation: "Plot initializer MeshUpdate requires its physical child/reference lifecycle"}
		}
		return e.initializeCurrentMeshUpdate(record, data.physical, slot, activeProcess.ParticleProcess)
	case "NiPSysSpawnModifier", "NiPSysColorModifier", "NiPSysGrowFadeModifier",
		"NiPSysBoxEmitter", "NiPSysAgeDeathModifier", "NiPSysPositionModifier",
		"NiPSysBoundUpdateModifier", "NiPSysMeshEmitter", "NiPSysGravityModifier",
		"NiPSysDragModifier", "NiPSysSphereEmitter", "NiPSysCylinderEmitter",
		"NiPSysColliderManager":
		return nil
	default:
		return fmt.Errorf("particle initialization: modifier %d (%s) has no supported initializer", record, kind)
	}
}
