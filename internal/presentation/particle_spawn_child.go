// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

type particleSpawnReservedBoundary struct {
	slot               uint16
	position, velocity [3]float32
	cause              error
}

func (e *particleSpawnReservedBoundary) Error() string {
	return fmt.Sprintf("Spawn retains Reserve slot %d before unfinished child suffix: %v", e.slot, e.cause)
}

func (e *particleSpawnReservedBoundary) Unwrap() error { return e.cause }

func particleSpawnSystemReference(owner *ParticleInstance, system particleMeshRef) (nap.CurrentAVReference, error) {
	if !system.present {
		return nap.CurrentAVReference{}, nil
	}
	if owner == nil || owner.currentImport == nil {
		return nap.CurrentAVReference{}, errors.New("Spawn System identity lacks its actual CURRENT import")
	}
	return owner.currentImport.AVReference(system.occurrence)
}
func particleSpawnCurrentWorld(ref nap.CurrentAVReference) (lsystem.DefinitionTransform, error) {
	tree, object, err := ref.Resolve()
	if err != nil {
		return lsystem.DefinitionTransform{}, err
	}
	world, err := tree.World(object)
	if err == nil {
		err = lsystem.ValidateInstanceTransform(world)
	}
	return world, err
}
func particleSpawnFiniteVector(v [3]float32) bool {
	return finiteBirth(v[0]) && finiteBirth(v[1]) && finiteBirth(v[2])
}

func (p particleColliderModifierPointer) spawnChildPrefix(now, contactTime float32, index uint16, systemOwner *ParticleInstance, system particleMeshRef, activeProcess *ParticleProcess, activeImport *nap.CurrentImport) error {
	if systemOwner == nil || !system.present {
		return errors.New("Spawn child reaches a NULL argument System")
	}
	source, err := systemOwner.borrowCurrentSystemData(system)
	if err != nil {
		return err
	}
	sourceArrays := borrowParticleSpawnArrays(source)
	sourceRef, err := particleSpawnSystemReference(systemOwner, system)
	if err != nil {
		return err
	}
	target, err := p.owner.currentModifierTarget(p.record)
	if err != nil {
		return err
	}
	targetRef, err := particleSpawnSystemReference(p.owner, target)
	if err != nil {
		return err
	}
	same := sourceRef == targetRef
	if int(index) >= len(sourceArrays.positions) {
		return fmt.Errorf("Spawn child Position read %d lacks reached storage", index)
	}
	position := meshVector(sourceArrays.positions[index])
	if int(index) >= len(sourceArrays.descriptions) {
		return fmt.Errorf("Spawn child velocity read %d lacks reached Description storage", index)
	}
	velocity := meshVector(sourceArrays.descriptions[index].Velocity)
	if !same {

		world, err := particleSpawnCurrentWorld(sourceRef)
		if err != nil {
			return err
		}
		if !particleSpawnFiniteVector(position) || !particleSpawnFiniteVector(velocity) {
			return errors.New("Spawn distinct-System math exceeds its qualified finite input domain")
		}
		position = lsystem.InstancePoint(world, position, lsystem.DefinitionPrecision24)
		velocity = lsystem.RotateInstanceVector(world.Rotation, velocity, lsystem.DefinitionPrecision24)
		if !particleSpawnFiniteVector(position) || !particleSpawnFiniteVector(velocity) {
			return errors.New("Spawn source World transform exceeds its qualified finite domain")
		}
		target, err = p.owner.currentModifierTarget(p.record)
		if err != nil {
			return err
		}
		targetRef, err = particleSpawnSystemReference(p.owner, target)
		if err != nil {
			return err
		}
		world, err = particleSpawnCurrentWorld(targetRef)
		if err != nil {
			return err
		}
		inverse, err := lsystem.InverseInstanceTransform(world, lsystem.DefinitionPrecision24)
		if err != nil {
			return err
		}
		position = lsystem.InstancePoint(inverse, position, lsystem.DefinitionPrecision24)
		velocity = lsystem.RotateInstanceVector(inverse.Rotation, velocity, lsystem.DefinitionPrecision24)
		if !particleSpawnFiniteVector(position) || !particleSpawnFiniteVector(velocity) {
			return errors.New("Spawn destination World transform exceeds its qualified finite domain")
		}
	}

	currentTarget, err := p.owner.currentModifierTarget(p.record)
	if err != nil {
		return err
	}
	destination, err := p.owner.borrowCurrentSystemData(currentTarget)
	if err != nil {
		return err
	}
	if destination.retired || destination.Source == nil {
		return errors.New("Spawn Reserve lacks its live physical capacity owner")
	}
	var slot uint16
	added := destination.Added
	if added == 0 {
		slot = destination.Active
		maximum, err := destination.current.Maximum()
		if err != nil {
			return err
		}
		full := slot >= maximum
		destination.Base = slot
		if full {
			return nil
		}
		destination.Added = 1
	} else {
		next := uint32(destination.Base) + uint32(added)
		maximum, err := destination.current.Maximum()
		if err != nil {
			return err
		}
		if next >= uint32(maximum) {
			return nil
		}
		slot = uint16(next)
		destination.Added = added + 1
	}

	child := particleSpawnChildStorage{source: sourceArrays, destination: borrowParticleSpawnArrays(destination), index: index, slot: slot, position: position}
	err = p.spawnChildScalars(now, contactTime, velocity, activeProcess, activeImport, &child)
	if err == nil {
		return nil
	}
	return &particleSpawnReservedBoundary{slot: slot, position: position, velocity: velocity, cause: err}
}
