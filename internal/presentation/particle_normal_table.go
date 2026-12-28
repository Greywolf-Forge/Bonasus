// SPDX-License-Identifier: MIT
package presentation

import "errors"

func (p *ParticleProcess) WithCurrentNormalTable(visit func(*[256]uint32) error) error {
	if p == nil || p.globals.Load() == nil {
		return errors.New("normal operation requires its initialized graphics particle process")
	}
	if visit == nil {
		return errors.New("normal operation lacks its reached table visitor")
	}
	return visit(&p.meshNormalTable)
}
