// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

type particleGravityCurrent struct {
	axis            [3]float32
	decay           float32
	strength        float32
	forceType       uint32
	turbulence      float32
	turbulenceScale float32
	object          nap.CurrentAVReference
	observed        bool

	observedObject particleMeshRef
	suffixIssue    error
	objectIssue    error
	targetIssue    error
}

func newParticleGravityCurrent(source *nap.NIFParticleGravity) *particleGravityCurrent {
	if source == nil {
		return nil
	}
	return &particleGravityCurrent{
		axis: meshVector(source.Axis), decay: source.Decay, strength: source.Strength,
		forceType: source.ForceType, turbulence: source.Turbulence,
		turbulenceScale: source.TurbulenceScale,
	}
}

func (e *ParticleInstance) currentGravityForUpdate(record int32) (*particleGravityCurrent, error) {
	if e == nil {
		return nil, errors.New("Gravity lacks its current receiver")
	}
	input, exists := e.modifierLinks.inputs[record]
	physical := e.modifierLinks.physical[record]
	payload := e.modifierLinks.payloads[record]
	if !exists || input.kind != "NiPSysGravityModifier" || input.gravity == nil ||
		physical.IsNull() || physical.Type() != input.kind || payload == nil ||
		payload.instance != e || payload.record != record || payload.nameFreed {
		return nil, errors.New("Gravity lacks its live physical current suffix")
	}
	return input.gravity, nil
}

func (e *ParticleInstance) linkCurrentGravity(r *nap.NIFRecordRange) error {
	input, exists := e.modifierLinks.inputs[int32(r.Index)]
	if !exists || input.gravity == nil || r.Modifier == nil || r.Modifier.Gravity == nil {
		return errors.New("Gravity Link lacks its completed loaded fields")
	}
	object := r.Modifier.Gravity.Object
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
	input.gravity.object = reference
	return nil
}

func (e *ParticleInstance) copyNativeGravity(source *ParticleInstance, record int32) error {
	old, err := source.currentGravityForUpdate(record)
	if err != nil {
		return err
	}
	if old.observed {
		return errors.New("Gravity native Copy requires physical source fields")
	}
	input, exists := e.modifierLinks.inputs[record]
	physical := e.modifierLinks.physical[record]
	payload := e.modifierLinks.payloads[record]
	if !exists || input.kind != "NiPSysGravityModifier" || physical.IsNull() ||
		physical.Type() != input.kind || payload == nil || payload.instance != e ||
		payload.record != record || payload.nameFreed {
		return errors.New("Gravity native Copy lacks its actual destination")
	}
	input.gravity = &particleGravityCurrent{
		axis: old.axis, decay: old.decay, strength: old.strength,
		forceType: old.forceType, turbulence: old.turbulence,
		turbulenceScale: old.turbulenceScale,
	}
	e.modifierLinks.inputs[record] = input
	return nil
}

func (e *ParticleInstance) processNativeGravity(source *ParticleInstance, record int32,
	lookupAV func(nap.CurrentAVReference) (nap.CurrentAVReference, bool, error)) error {
	if e == nil || source == nil {
		return errors.New("Gravity native Process lacks its actual source/context")
	}
	self := source.modifierLinks.physical[record]
	destination, selfHit, err := e.nativeColliderProcess.LookupModifier(self)
	if err != nil {
		return err
	}
	old, err := source.currentGravityForUpdate(record)
	if err != nil {
		return err
	}
	if old.observed {
		return errors.New("gravity object is a detached snapshot")
	}
	object := old.object
	if object.IsNull() {
		return nil
	}
	if lookupAV == nil {
		return errors.New("gravity object mapping is unavailable")
	}
	mapped, hit, err := lookupAV(object)
	if err != nil {
		return err
	}
	store := "gravity reuse object"
	if !hit {
		current, err := source.currentGravityForUpdate(record)
		if err != nil {
			return err
		}
		mapped = current.object
		store = "gravity store object"
	}
	if !selfHit || destination.IsNull() {
		return fmt.Errorf("%s: write lacks its mapped destination", store)
	}
	for id, actual := range e.modifierLinks.physical {
		if actual != destination {
			continue
		}
		next, err := e.currentGravityForUpdate(id)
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
