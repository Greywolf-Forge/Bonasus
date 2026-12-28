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
