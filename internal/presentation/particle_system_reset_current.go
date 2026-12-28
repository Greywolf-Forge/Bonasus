// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/nap"
)

type particleSystemResetFrame struct {
	target                           nap.CurrentAVReference
	capturedSystem                   *particleSystemState
	capturedData                     nap.CurrentParticleDataReference
	operand                          particleDataOperand
	cursor                           uint32
	maximum                          uint16
	phase                            string
	dataComplete                     bool
	output                           nap.CurrentAVReference
	outputHeld, outputReleaseEntered bool
}

type particleSystemResetPrefixError struct {
	cause error
	frame *particleSystemResetFrame
}

func (e *particleSystemResetPrefixError) Error() string { return e.cause.Error() }
func (e *particleSystemResetPrefixError) Unwrap() error { return e.cause }

func (e *ParticleInstance) resetCurrentParticleSystem(target nap.CurrentAVReference) error {
	return e.resetParticleSystem(particleSystemReceiver{instance: e, target: target})
}

func (e *ParticleInstance) resetParticleSystem(receiver particleSystemReceiver) (returned error) {
	frame := &particleSystemResetFrame{target: receiver.target, phase: "system reset state"}
	defer func() {
		if returned != nil {
			returned = &particleSystemResetPrefixError{cause: returned, frame: frame}
		}
	}()
	state, record, err := receiver.state()
	if err != nil {
		return err
	}
	frame.capturedSystem = state
	frame.operand, err = receiver.captureData(state)
	if err != nil {
		return err
	}
	frame.capturedData = frame.operand.physical
	frame.phase = "system reset clear data"
	if err := frame.resetDataZero(); err != nil {
		return err
	}
	frame.dataComplete = true
	frame.phase = "system reset borrow data"
	data, err := frame.dataOperand().borrow()
	if err != nil {
		return err
	}
	data.Added = 0
	frame.phase = "system reset reset base"
	data.Base = 0

	frame.phase = "system reset refresh state"
	current, _, err := receiver.state()
	if err != nil {
		return err
	}
	if current != state {
		return errors.New("reset particles: captured system was lost")
	}
	names := e.modifierLinks.names[record]
	if names == nil {
		return errors.New("reset particles: modifier list head is missing")
	}
	list := names.list
	frame.phase = "system reset reset time"
	state.previous = -math.MaxFloat32
	for cursor := 0; cursor < len(list); {
		frame.phase = "system reset read modifier"
		modifier := list[cursor]
		_, kind, err := receiver.modifier(modifier, "system reset read modifier")
		if err != nil {
			return err
		}
		next := cursor + 1
		frame.phase = "system reset dispatch modifier"
		switch kind {
		case "NiPSysSpawnModifier", "NiPSysBoxEmitter", "NiPSysMeshEmitter",
			"NiPSysSphereEmitter", "NiPSysCylinderEmitter",
			"NiPSysMeshUpdateModifier", "NiPSysAgeDeathModifier", "NiPSysPositionModifier",
			"NiPSysGrowFadeModifier", "NiPSysColorModifier",
			"NiPSysDragModifier", "NiPSysRotationModifier", "NiPSysBoundUpdateModifier",
			"NiPSysGravityModifier",
			"NiPSysColliderManager":

		default:
			return fmt.Errorf("reset particles: unsupported reset on modifier %d (%s)", modifier, kind)
		}
		if next < len(list) && (state.mapRetired || state.modifierRetireIndex != 0) {
			return errors.New("reset particles: next modifier was retired before reset resumed")
		}
		cursor = next
	}
	frame.phase = "system reset reset controllers"
	if err := receiver.resetControllers(); err != nil {
		return err
	}
	frame.phase = "system reset finish"
	return nil
}

func (frame *particleSystemResetFrame) resetDataZero() error {
	data, err := frame.dataOperand().borrow()
	if err != nil {
		return err
	}
	switch frame.dataOperand().kind() {
	case "NiPSysData":
		frame.phase = "system reset clear particles"
	case "NiMeshPSysData":

		for uint16(frame.cursor) < data.Active {
			frame.phase = "system reset get mesh"
			node, err := meshMutationNode(frame.capturedData, frame.phase)
			if err != nil {
				return err
			}
			frame.phase = "system reset detach child"
			frame.output, err = node.DetachChildAt(uint16(frame.cursor))
			if err != nil {
				return err
			}
			frame.outputHeld = !frame.output.IsNull()
			frame.outputReleaseEntered = false
			if frame.outputHeld {
				frame.phase = "system reset release child"
				frame.outputReleaseEntered = true
				if err := frame.output.Release(); err != nil {
					return err
				}
				frame.outputHeld = false
			}
			frame.phase = "system reset advance"
			frame.cursor++
			data, err = frame.dataOperand().borrow()
			if err != nil {
				return err
			}

		}
		frame.phase = "system reset mesh capacity"
	default:
		return fmt.Errorf("reset particles: unsupported data reset on %s", frame.dataOperand().kind())
	}

	frame.maximum, err = frame.dataOperand().maximum()
	if err != nil {
		return err
	}
	if frame.dataOperand().kind() == "NiMeshPSysData" {
		frame.phase = "system reset clear mesh active count"
	} else {
		frame.phase = "system reset clear active count"
	}
	data, err = frame.dataOperand().borrow()
	if err != nil {
		return err
	}
	data.Active = 0
	return nil
}

func (frame *particleSystemResetFrame) dataOperand() particleDataOperand {
	if frame.operand.values != nil {
		return frame.operand
	}
	return particleDataOperand{physical: frame.capturedData}
}
