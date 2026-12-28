// SPDX-License-Identifier: MIT
package presentation

import "errors"

func (p *particleDataPayload) ParticleGeometryVerticesPresent() (bool, error) {
	if p == nil || p.data == nil || p.data.retired || p.data.current.IsNull() || p.data.physicalPayload != p {
		return false, errors.New("Particle Geometry predicate lacks its live physical payload")
	}
	members, err := p.data.current.Members()
	if err != nil {
		return false, err
	}
	if members != p {
		return false, errors.New("Particle Geometry predicate reached a foreign payload")
	}
	return p.data.Positions != nil, nil
}
