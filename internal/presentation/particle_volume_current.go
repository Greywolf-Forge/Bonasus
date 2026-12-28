// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

type particleVolumeCurrent struct {
	object         nap.CurrentAVReference
	observed       bool
	observedObject particleMeshRef
	suffixIssue    error
	objectIssue    error
	targetIssue    error
}

func particleVolumeKind(kind string) bool {
	switch kind {
	case "NiPSysBoxEmitter", "NiPSysCylinderEmitter", "NiPSysSphereEmitter":
		return true
	}
	return false
}

func (e *ParticleInstance) currentVolumeObject(record int32) (*particleVolumeCurrent, error) {
	if e == nil {
		return nil, errors.New("Volume lacks its current receiver")
	}
	input, exists := e.modifierLinks.inputs[record]
	physical := e.modifierLinks.physical[record]
	payload := e.modifierLinks.payloads[record]
	if !exists || !particleVolumeKind(input.kind) || input.volume == nil ||
		physical.IsNull() || physical.Type() != input.kind || payload == nil ||
		payload.instance != e || payload.record != record || payload.nameFreed {
		return nil, errors.New("Volume lacks its live physical current suffix")
	}
	return input.volume, nil
}

func (e *ParticleInstance) linkCurrentVolume(r *nap.NIFRecordRange) error {
	input, exists := e.modifierLinks.inputs[int32(r.Index)]
	if !exists || input.volume == nil || r.Modifier == nil || r.Modifier.Volume == nil {
		return errors.New("Volume Link lacks its loaded constructor")
	}
	object := r.Modifier.Volume.Object
	var reference nap.CurrentAVReference
	var err error
	if object != -1 {
		if e.sourceDataView != nil {
			reference, err = e.sourceDataView.AVForRecord(int(object))
		} else {
			var occurrence int
			occurrence, err = e.currentImport.RecordOccurrence(int(object))
			if err == nil {
				reference, err = e.currentImport.AVReference(occurrence)
			}
		}
		if err != nil {
			return err
		}
	}
	input.volume.object = reference
	return nil
}

func (e *ParticleInstance) processNativeVolume(source *ParticleInstance, record int32,
	lookupAV func(nap.CurrentAVReference) (nap.CurrentAVReference, bool, error)) error {
	if e == nil || source == nil {
		return errors.New("Volume native Process lacks its actual source/context")
	}
	return e.processNativeVolumeFields(source, record, e.nativeColliderProcess.LookupModifier, lookupAV)
}

func (e *ParticleInstance) processNativeVolumeFields(source *ParticleInstance, record int32,
	lookupSelf func(nap.CurrentParticleModifierReference) (nap.CurrentParticleModifierReference, bool, error),
	lookupAV func(nap.CurrentAVReference) (nap.CurrentAVReference, bool, error)) error {
	if e == nil || source == nil || lookupSelf == nil {
		return errors.New("Volume native Process lacks its actual self lookup")
	}
	self := source.modifierLinks.physical[record]
	destination, selfHit, err := lookupSelf(self)
	if err != nil {
		return err
	}
	old, err := source.currentVolumeObject(record)
	if err != nil {
		return err
	}
	if old.observed {
		return errors.New("volume modifier: object is a detached snapshot")
	}
	object := old.object
	if object.IsNull() {
		return nil
	}
	if lookupAV == nil {
		return errors.New("volume modifier: object mapping is missing")
	}
	mapped, hit, err := lookupAV(object)
	if err != nil {
		return err
	}
	store := "volume reuse object"
	if !hit {
		current, err := source.currentVolumeObject(record)
		if err != nil {
			return err
		}
		mapped = current.object
		store = "volume store object"
	}
	if !selfHit || destination.IsNull() {
		return fmt.Errorf("%s: write lacks its mapped destination", store)
	}
	for id, actual := range e.modifierLinks.physical {
		if actual != destination {
			continue
		}
		next, err := e.currentVolumeObject(id)
		if err != nil {
			return fmt.Errorf("%s: write: %w", store, err)
		}
		if next.observed {
			return fmt.Errorf("%s: write reaches a detached destination", store)
		}
		next.object = mapped
		return nil
	}
	return fmt.Errorf("%s: write has no actual destination projection", store)
}

func (e *ParticleInstance) currentVolumeFrame(record int32) (lsystem.DefinitionTransform, error) {
	return e.volumeFrame(record, nil)
}

func (e *ParticleInstance) volumeFrame(record int32, plot *nap.CurrentPlotParticleSystem) (lsystem.DefinitionTransform, error) {
	receiver := particleSystemReceiver{instance: e, plot: plot}
	volume, err := receiver.volumeForBirth(record)
	if err != nil {
		return lsystem.DefinitionTransform{}, err
	}
	if plot == nil && volume.observed {
		return lsystem.DefinitionTransform{}, errors.New("volume modifier: object storage is missing")
	}
	if !receiver.volumeHasObject(volume) {
		globals, ok := e.process.Globals()
		if !ok {
			return lsystem.DefinitionTransform{}, errors.New("bound Volume has no process constructor origin")
		}
		return lsystem.DefinitionTransform{Rotation: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1, Translation: globals.ConstructorOrigin}, nil
	}
	world, err := receiver.volumeObjectWorld(volume)
	if err != nil {
		return world, fmt.Errorf("volume modifier: object transform: %w", err)
	}
	target, err := e.currentModifierTarget(record)
	if err != nil {
		return world, fmt.Errorf("volume modifier: target: %w", err)
	}
	if !target.present {
		return world, errors.New("volume modifier: current target is null")
	}
	system, err := receiver.volumeTargetWorld(volume, target)
	if err != nil {
		return system, fmt.Errorf("volume modifier: target transform: %w", err)
	}
	if system.Scale == 0 {
		world, system, err = e.collapsedModifierFrames(plot, volume.object, volume.observedObject, target)
		if err != nil {
			return system, fmt.Errorf("volume modifier: inverse target transform: %w", err)
		}
	}
	inverse, err := lsystem.InverseInstanceTransform(system, lsystem.DefinitionPrecision24)
	if err != nil {
		return inverse, fmt.Errorf("volume modifier: inverse target transform: %w", err)
	}
	relative, err := lsystem.ComposeInstanceTransform(inverse, world, lsystem.DefinitionPrecision24)
	if err != nil {
		return relative, fmt.Errorf("volume modifier: relative transform: %w", err)
	}
	return relative, nil
}
