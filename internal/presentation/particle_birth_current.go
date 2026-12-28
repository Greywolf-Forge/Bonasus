// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

func (s *particleEmitter) birthCurrent(d *nap.EmissionDemand) (bool, error) {
	if s == nil || s.parent == nil {
		return false, fmt.Errorf("missing reached CURRENT emitter %d", d.Modifier)
	}
	e := s.parent

	if !e.directParticleImport() && (e.source != nil || e.currentImport != nil || e.modifierLinks.started ||
		e.modifierLinks.physical != nil || e.modifierLinks.payloads != nil) {
		return s.birthBoundCurrent(d)
	}
	data, err := e.currentModifierData(d.Modifier)
	if err != nil {
		return false, err
	}

	if len(d.Offsets) == 0 {
		return true, nil
	}
	target, err := e.currentModifierTarget(d.Modifier)
	if err != nil {
		return false, err
	}
	index, exists := e.byOccurrence[target.occurrence]
	if !exists || index < 0 || index >= len(e.particles) || e.particles[index].Template == nil {
		return false, errors.New("CURRENT emitter target lacks its retained initializer owner")
	}
	plan := e.particles[index].Template.births[d.Modifier]
	if plan == nil {
		return false, fmt.Errorf("CURRENT emitter %d target lacks its reached initializer plan", d.Modifier)
	}

	return s.birthWithTarget(d, data, plan)
}
