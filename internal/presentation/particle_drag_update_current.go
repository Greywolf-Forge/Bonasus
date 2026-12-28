// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

func (e *ParticleInstance) currentDragForUpdate(record int32) (*particleDragCurrent, error) {
	if e == nil {
		return nil, errors.New("drag modifier has no active instance")
	}
	input, exists := e.modifierLinks.inputs[record]
	physical := e.modifierLinks.physical[record]
	payload := e.modifierLinks.payloads[record]
	if !exists || input.kind != "NiPSysDragModifier" || input.drag == nil ||
		physical.IsNull() || physical.Type() != input.kind || payload == nil ||
		payload.instance != e || payload.record != record || payload.nameFreed {
		return nil, errors.New("drag modifier has no live runtime state")
	}
	return input.drag, nil
}

func (e *ParticleInstance) updateCurrentDrag(record int32, capturedData nap.CurrentParticleDataReference, at float32) error {
	return e.updateParticleDrag(record, particleDataOperand{physical: capturedData}, at)
}

func (e *ParticleInstance) updateParticleDrag(record int32, operand particleDataOperand, at float32) error {
	drag, err := operand.dragForUpdate(e, record)
	if err != nil {
		return err
	}
	if !(drag.parameters.percentage > 0) {
		return nil
	}
	data, err := operand.borrow()
	if err != nil {
		return fmt.Errorf("drag input data: %w", err)
	}
	if data.Active == 0 {
		return nil
	}
	if operand.values == nil && drag.observed {
		return errors.New("drag object is a detached snapshot")
	}
	if operand.values != nil && drag.objectReadIssue != nil {
		return drag.objectReadIssue
	}
	objectPresent := drag.hasObject()
	if !objectPresent {
		return nil
	}
	return applyParticleDrag(data, at, &drag.parameters, objectPresent, func() (lsystem.DefinitionTransform, error) {
		object, err := operand.dragObjectWorld(e, drag)
		if err != nil {
			return object, fmt.Errorf("drag object transform: %w", err)
		}
		target, err := e.currentModifierTarget(record)
		if err != nil {
			return object, fmt.Errorf("drag target: %w", err)
		}
		if !target.present {
			return object, errors.New("current drag target is null")
		}
		system, err := operand.dragTargetWorld(e, drag, target)
		if err != nil {
			return system, fmt.Errorf("drag target transform: %w", err)
		}
		if system.Scale == 0 {
			object, system, err = e.collapsedModifierFrames(operand.plotSystem(), drag.object, drag.observedObject, target)
			if err != nil {
				return system, fmt.Errorf("inverse drag target transform: %w", err)
			}
		}
		inverse, err := lsystem.InverseInstanceTransform(system, lsystem.DefinitionPrecision24)
		if err != nil {
			return inverse, fmt.Errorf("inverse drag target transform: %w", err)
		}
		relative, err := lsystem.ComposeInstanceTransform(inverse, object, lsystem.DefinitionPrecision24)
		if err != nil {
			return relative, fmt.Errorf("relative drag transform: %w", err)
		}
		return relative, nil
	})
}
