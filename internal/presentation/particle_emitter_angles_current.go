// SPDX-License-Identifier: MIT
package presentation

func (e *ParticleInstance) GetCurrentParticleEmitterDeclination(record int32) (float32, error) {
	input, err := e.currentEmitterFloatInput(record)
	return input.declination, err
}

func (e *ParticleInstance) SetCurrentParticleEmitterDeclination(record int32, value float32) error {
	input, err := e.currentEmitterFloatInput(record)
	if err != nil {
		return err
	}
	input.declination = value
	e.modifierLinks.inputs[record] = input
	return nil
}

func (e *ParticleInstance) GetCurrentParticleEmitterPlanarAngle(record int32) (float32, error) {
	input, err := e.currentEmitterFloatInput(record)
	return input.planarAngle, err
}

func (e *ParticleInstance) SetCurrentParticleEmitterPlanarAngle(record int32, value float32) error {
	input, err := e.currentEmitterFloatInput(record)
	if err != nil {
		return err
	}
	input.planarAngle = value
	e.modifierLinks.inputs[record] = input
	return nil
}
