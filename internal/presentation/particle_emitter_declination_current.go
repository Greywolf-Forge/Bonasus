// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

func (e *ParticleInstance) currentEmitterFloatInput(record int32) (particleModifierNameInput, error) {
	if e == nil {
		return particleModifierNameInput{}, errors.New("CURRENT Emitter has no runtime owner")
	}
	input, found := e.modifierLinks.inputs[record]
	if !found {
		return input, fmt.Errorf("CURRENT Emitter #%d has no physical Modifier input", record)
	}
	switch input.kind {
	case "NiPSysBoxEmitter", "NiPSysCylinderEmitter", "NiPSysSphereEmitter", "NiPSysMeshEmitter":
		return input, nil
	default:
		return input, fmt.Errorf("CURRENT Modifier #%d %s has no typed Emitter scalar fields", record, input.kind)
	}
}

func (e *ParticleInstance) SetCurrentParticleEmitterFloat(record int32, field nap.CurrentParticleEmitterField, value float32) error {
	input, err := e.currentEmitterFloatInput(record)
	if err != nil {
		return err
	}
	switch field {
	case nap.CurrentParticleEmitterSpeed:
		input.speed = value
	case nap.CurrentParticleEmitterPlanarAngleVariation:
		input.planarAngleVariation = value
	case nap.CurrentParticleEmitterLifespan:
		input.lifespan = value
	default:
		return fmt.Errorf("CURRENT Emitter #%d has no float field %#x", record, uint32(field))
	}
	e.modifierLinks.inputs[record] = input
	return nil
}

func (e *ParticleInstance) GetCurrentParticleEmitterDeclinationVariation(record int32) (float32, error) {
	input, err := e.currentEmitterFloatInput(record)
	return input.declinationVariation, err
}

func (e *ParticleInstance) SetCurrentParticleEmitterDeclinationVariation(record int32, value float32) error {
	input, err := e.currentEmitterFloatInput(record)
	if err != nil {
		return err
	}
	input.declinationVariation = value
	e.modifierLinks.inputs[record] = input
	return nil
}
