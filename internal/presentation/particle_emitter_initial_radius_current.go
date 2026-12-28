// SPDX-License-Identifier: MIT
package presentation

func (e *ParticleInstance) GetCurrentParticleEmitterInitialRadius(record int32) (float32, error) {
	input, err := e.currentEmitterFloatInput(record)
	return input.initialRadius, err
}

func (e *ParticleInstance) SetCurrentParticleEmitterInitialRadius(record int32, value float32) error {
	input, err := e.currentEmitterFloatInput(record)
	if err != nil {
		return err
	}
	input.initialRadius = value
	e.modifierLinks.inputs[record] = input
	return nil
}
