// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (p *particleDataPayload) ParticleDataActiveCount(reference nap.CurrentParticleDataReference) (uint16, error) {
	data, err := borrowCurrentParticleData(reference)
	if err != nil {
		return 0, err
	}
	if p == nil || p.data != data {
		return 0, errors.New("particle count receiver differs from the borrowed Data allocation")
	}
	return data.Active, nil
}

func (e *ParticleInstance) ObserveCurrentEmission(owner *nap.CurrentImport, occurrence int, reference nap.CurrentParticleDataReference) (nap.CurrentEmissionSample, error) {
	var out nap.CurrentEmissionSample
	if e == nil || owner == nil || owner != e.currentImport {
		return out, errors.New("particle observation requires the current import")
	}
	data, err := e.borrowCurrentSystemData(particleMeshRef{occurrence: occurrence, present: true})
	if err != nil {
		return out, err
	}
	if data.current != reference {
		return out, errors.New("particle observation lost its live System data")
	}
	out.Capacity, err = reference.Maximum()
	if err != nil {
		return out, err
	}
	out.Added = data.Added
	for i := range e.emitters {
		slot := &e.emitters[i]
		if slot.occurrence != occurrence {
			continue
		}
		out.Batches += slot.batches
		out.Born += slot.born
		out.RandomDraws += slot.draws
	}
	return out, nil
}
