// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

type particleAgeDeathCurrent struct {
	spawnOnDeath byte
	spawn        particleAgeDeathPointer
}

type particleAgeDeathPointer struct {
	reference nap.CurrentAgeDeathSpawnReference
	owner     *ParticleInstance
	record    int32
}

type particleAgeDeathLookup func(particleAgeDeathPointer) (particleAgeDeathPointer, bool, error)

func (p particleAgeDeathPointer) isNull() bool { return p.reference.IsNull() }

func (p particleAgeDeathPointer) spawnCurrent(now, corrected float32, index uint16, systemOwner *ParticleInstance, system particleMeshRef, activeProcess *ParticleProcess, activeImport *nap.CurrentImport) error {
	if p.isNull() || p.owner == nil {
		return errors.New("spawn modifier reference is null or unresolved")
	}
	actual := p.owner.modifierLinks.physical[p.record]
	if actual.IsNull() || p.reference != actual.AgeDeathSpawnReference() {
		return errors.New("spawn reference differs from the modifier instance")
	}
	return (particleColliderModifierPointer{owner: p.owner, record: p.record}).spawnCurrent(now, corrected, index, systemOwner, system, activeProcess, activeImport)
}

func (e *ParticleInstance) currentAgeDeath(record int32) (particleAgeDeathCurrent, error) {
	if e == nil {
		return particleAgeDeathCurrent{}, errors.New("AgeDeath lacks its current receiver")
	}
	input, exists := e.modifierLinks.inputs[record]
	physical := e.modifierLinks.physical[record]
	payload := e.modifierLinks.payloads[record]
	if !exists || input.kind != "NiPSysAgeDeathModifier" || physical.IsNull() ||
		physical.Type() != input.kind || payload == nil || payload.nameFreed {
		return particleAgeDeathCurrent{}, errors.New("AgeDeath lacks its live physical current suffix")
	}
	return input.ageDeath, nil
}

func (e *ParticleInstance) linkCurrentAgeDeath(r *nap.NIFRecordRange) error {
	var record int32
	found := false
	for _, ref := range r.References {
		if ref.Role == "spawn-modifier" {
			record, found = ref.Value, true
			break
		}
	}
	if !found {
		return errors.New("AgeDeath Link lacks its queued raw reference")
	}

	if e.directParticleImport() {
		input, ok := e.modifierLinks.inputs[int32(r.Index)]
		if !ok || input.kind != "NiPSysAgeDeathModifier" || !input.ageDeath.spawn.isNull() {
			return errors.New("direct AgeDeath Link lacks its loaded modifier")
		}
		if record < -1 || e.source == nil || e.source.Walk == nil || int(record) >= len(e.source.Walk.Records) {
			return errors.New("direct AgeDeath Link has an invalid Spawn index")
		}
		return nil
	}
	if _, err := e.currentAgeDeath(int32(r.Index)); err != nil {
		return err
	}
	if e.sourceDataView == nil {
		return errors.New("AgeDeath Link requires its existing SOURCE factory table")
	}
	reference, err := e.sourceDataView.AgeDeathSpawnReference(int(record))
	if err != nil {
		return err
	}
	var pointer particleAgeDeathPointer
	if !reference.IsNull() {
		pointer = particleAgeDeathPointer{reference: reference, owner: e, record: record}
	}
	input := e.modifierLinks.inputs[int32(r.Index)]
	input.ageDeath.spawn = pointer
	e.modifierLinks.inputs[int32(r.Index)] = input
	return nil
}

func (e *ParticleInstance) copyNativeAgeDeathFlag(source *ParticleInstance, record int32) {
	input := e.modifierLinks.inputs[record]
	input.ageDeath.spawnOnDeath = source.modifierLinks.inputs[record].ageDeath.spawnOnDeath
	e.modifierLinks.inputs[record] = input
}

func (e *ParticleInstance) lookupNativeAgeDeathPointer(old particleAgeDeathPointer) (particleAgeDeathPointer, bool, error) {
	reference, hit, err := e.nativeColliderProcess.LookupAgeDeathSpawn(old.reference)
	if err != nil || !hit {
		return particleAgeDeathPointer{}, hit, err
	}
	if reference.IsNull() {
		return particleAgeDeathPointer{}, true, nil
	}
	for record, actual := range e.modifierLinks.physical {
		if reference == actual.AgeDeathSpawnReference() {
			return particleAgeDeathPointer{reference: reference, owner: e, record: record}, true, nil
		}
	}
	return particleAgeDeathPointer{}, false, errors.New("AgeDeath native mapped Modifier has no actual destination projection")
}

func (e *ParticleInstance) processNativeAgeDeath(source *ParticleInstance, record int32) error {
	return processNativeAgeDeathFields(source, record, e.lookupNativeAgeDeathPointer)
}

func processNativeAgeDeathFields(source *ParticleInstance, record int32, lookup particleAgeDeathLookup) error {
	if source == nil || lookup == nil {
		return errors.New("AgeDeath native Process lacks its source/map receiver")
	}
	self := source.modifierLinks.physical[record]
	if self.IsNull() {
		return errors.New("AgeDeath native Process lacks its actual source allocation")
	}
	fresh, hit, err := lookup(particleAgeDeathPointer{reference: self.AgeDeathSpawnReference(), owner: source, record: record})
	if err != nil {
		return err
	}
	if !hit {
		return errors.New("lifetime modifier has no registered instance")
	}
	old, err := source.currentAgeDeath(record)
	if err != nil {
		return err
	}
	if old.spawn.isNull() {
		return nil
	}
	mapped, hit, err := lookup(old.spawn)
	if err != nil {
		return err
	}
	if !hit {
		current, err := source.currentAgeDeath(record)
		if err != nil {
			return err
		}
		mapped = current.spawn
	}
	if fresh.isNull() || fresh.owner == nil {
		return errors.New("AgeDeath native raw store reaches a NULL destination")
	}
	actual := fresh.owner.modifierLinks.physical[fresh.record]
	if actual.IsNull() || fresh.reference != actual.AgeDeathSpawnReference() {
		return errors.New("AgeDeath native raw store lacks its mapped actual allocation")
	}
	if _, err := fresh.owner.currentAgeDeath(fresh.record); err != nil {
		return fmt.Errorf("AgeDeath native raw store: %w", err)
	}
	input := fresh.owner.modifierLinks.inputs[fresh.record]
	input.ageDeath.spawn = mapped
	fresh.owner.modifierLinks.inputs[fresh.record] = input
	return nil
}
