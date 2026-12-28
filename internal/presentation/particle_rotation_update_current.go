// SPDX-License-Identifier: MIT
package presentation

import (
	"fmt"

	"bonasusx5/internal/nap"
)

func updateCurrentParticleRotation(capturedData nap.CurrentParticleDataReference, at float32, activeProcess *ParticleProcess) error {
	return updateParticleRotationOperand(particleDataOperand{physical: capturedData}, at, activeProcess)
}

func updateParticleRotationOperand(operand particleDataOperand, at float32, activeProcess *ParticleProcess) error {
	data, err := operand.borrow()
	if err != nil {
		return fmt.Errorf("rotation modifier: captured data: %w", err)
	}
	return updateParticleRotation(data, at, activeProcess)
}
