// SPDX-License-Identifier: MIT
package presentation

import (
	"bonasusx5/internal/nap"
	"fmt"
	"math"
)

type particleSystemState struct {
	mapRetired          bool
	modifierRetireIndex int
	data                nap.CurrentParticleDataSlot
	worldSpace          byte
	worldSpaceKnown     bool
	previous            float32
	resetRequested      byte
}

func newParticleSystemState() particleSystemState {

	return particleSystemState{worldSpace: 1, worldSpaceKnown: true, previous: math.Float32frombits(0xff7fffff)}
}

func (e *ParticleInstance) currentModifierPrevious(modifier int32) (float32, error) {
	target, err := e.currentModifierTarget(modifier)
	if err != nil {
		return 0, err
	}
	if !target.present {
		return 0, fmt.Errorf("CURRENT Modifier #%d has a NULL target System", modifier)
	}
	index, exists := e.byOccurrence[target.occurrence]
	if !exists || index < 0 || index >= len(e.systemStates) {
		return 0, fmt.Errorf("CURRENT Modifier #%d target occurrence %d has no typed System clock owner", modifier, target.occurrence)
	}
	return e.systemStates[index].previous, nil
}
