// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

func (e *ParticleInstance) borrowCurrentSystemData(system particleMeshRef) (*ParticleData, error) {
	if e == nil || e.currentImport == nil || e.currentImport.Runtime() != e {
		return nil, errors.New("Particle System+B4 requires its actual CURRENT owner")
	}
	if !system.present {
		return nil, errors.New("Particle System+B4 reaches a NULL System")
	}
	index, exists := e.byOccurrence[system.occurrence]
	if !exists || index < 0 || index >= len(e.systemStates) {
		return nil, fmt.Errorf("Particle System+B4 occurrence %d lacks its reached System slot", system.occurrence)
	}
	reference := e.systemStates[index].data.Borrow()
	data, err := borrowCurrentParticleData(reference)
	if err != nil {
		return nil, fmt.Errorf("Particle System+B4 at occurrence %d: %w", system.occurrence, err)
	}
	return data, nil
}

func borrowCurrentParticleData(reference nap.CurrentParticleDataReference) (*ParticleData, error) {
	members, err := reference.Members()
	if err != nil {
		return nil, err
	}
	payload, ok := members.(*particleDataPayload)
	if !ok || payload == nil || payload.data == nil || payload.data.retired || payload.data.current != reference {
		return nil, errors.New("ParticleData lacks its live bound typed payload")
	}
	return payload.data, nil
}
