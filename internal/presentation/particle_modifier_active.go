// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
)

func (e *ParticleInstance) GetCurrentParticleModifierActive(record int32) (uint8, error) {
	if e == nil {
		return 0, errors.New("CURRENT ModifierActive has no runtime owner")
	}
	input, found := e.modifierLinks.inputs[record]
	if !found {
		return 0, fmt.Errorf("CURRENT Modifier #%d has no physical Active slot", record)
	}
	return input.active, nil
}

func (e *ParticleInstance) SetCurrentParticleModifierActive(record int32, word uint32) error {
	if e == nil {
		return errors.New("CURRENT ModifierActive has no runtime owner")
	}
	input, found := e.modifierLinks.inputs[record]
	if !found {
		return fmt.Errorf("CURRENT Modifier #%d has no physical Active slot", record)
	}
	switch input.kind {
	case "NiPSysDragModifier", "NiPSysAgeDeathModifier", "NiPSysPositionModifier":
	default:
		return fmt.Errorf("CURRENT Modifier #%d %s requires its typed Active virtual48", record, input.kind)
	}
	input.active = byte(word)
	e.modifierLinks.inputs[record] = input
	return nil
}
