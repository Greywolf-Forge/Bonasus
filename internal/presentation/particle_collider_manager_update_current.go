// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/nap"
)

type particleColliderManagerFrame struct {
	capturedData nap.CurrentParticleDataReference
	record       int32
	index        uint16
	cursor       uint32
	phase        string
	previous     float32
	candidate    float32
	first        particleCollider
	result       particleCollider
}

type particleColliderManagerPrefixError struct {
	frame *particleColliderManagerFrame
	err   error
}

func (e *particleColliderManagerPrefixError) Error() string {
	return fmt.Sprintf("collider manager %s, record %d, index %d, cursor %d: %v",
		e.frame.phase, e.frame.record, e.frame.index, e.frame.cursor, e.err)
}
func (e *particleColliderManagerPrefixError) Unwrap() error { return e.err }

func (e *ParticleInstance) currentColliderManagerForUpdate(record int32) (*particleColliderManagerCurrent, error) {
	if e == nil {
		return nil, errors.New("ColliderManager lacks its current receiver")
	}
	input, exists := e.modifierLinks.inputs[record]
	physical := e.modifierLinks.physical[record]
	payload := e.modifierLinks.payloads[record]
	manager := e.colliderManagers[record]
	if !exists || input.kind != "NiPSysColliderManager" ||
		physical.IsNull() || physical.Type() != input.kind || payload == nil ||
		payload.instance != e || payload.record != record || payload.nameFreed ||
		manager == nil || manager.parent != e || manager.modifier != record {
		return nil, errors.New("ColliderManager lacks its live physical current suffix")
	}
	count, err := physical.ReferenceCount()
	if err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, errors.New("ColliderManager reaches a terminal physical receiver")
	}
	return manager, nil
}

func currentPlanarVirtualReceiver(raw particleCollider) (*particlePlanarCurrent, error) {
	collider, ok := raw.(*particlePlanarCurrent)
	if !ok || collider == nil || collider.parent == nil || collider.snapshot ||
		collider.retired || collider.physical.IsNull() {
		return nil, errors.New("Collider virtual requires its actual current Planar receiver")
	}
	count, err := collider.physical.ReferenceCount()
	if err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, errors.New("Collider virtual reaches a terminal physical receiver")
	}
	return collider, nil
}

func (e *ParticleInstance) updateCurrentColliderManagerCaptured(record int32, capturedData nap.CurrentParticleDataReference, at float32) error {
	return e.updateParticleColliderManager(record, particleDataOperand{physical: capturedData}, at)
}

func (e *ParticleInstance) updateParticleColliderManager(record int32, operand particleDataOperand, at float32) (returned error) {
	frame := &particleColliderManagerFrame{capturedData: operand.physical, record: record, phase: "collision read manager"}
	defer func() {
		if returned != nil {
			returned = &particleColliderManagerPrefixError{frame: frame, err: returned}
		}
	}()
	manager, err := operand.colliderManagerForUpdate(e, record)
	if err != nil {
		return err
	}
	frame.first = manager.state.first
	var data *ParticleData
	if frame.first != nil {
		frame.phase = "collision read counts"
		data, err = operand.borrow()
		if err != nil {
			return err
		}
		if data.Active > 0 {
			frame.phase = "collision update collider"
			collider, err := operand.planarVirtualReceiver(frame.first)
			if err != nil {
				return err
			}
			if err := collider.updateColliderWorldOperand(operand); err != nil {
				return err
			}
		}
	}
	frame.phase = "collision refresh counts"
	data, err = operand.borrow()
	if err != nil {
		return err
	}
	if data.Active == 0 {
		frame.phase = "collision finish"
		return nil
	}
	now := at
	for {
		frame.index = uint16(frame.cursor)
		frame.phase = "collision get target"
		target, err := e.currentModifierTarget(record)
		if err != nil {
			return err
		}
		frame.phase = "collision validate target"
		if !target.present {
			return errors.New("ColliderManager reaches a NULL Target for System.previous")
		}
		if operand.values != nil && target == manager.observedTarget && manager.targetIssue != nil {
			return manager.targetIssue
		}
		system, exists := e.byOccurrence[target.occurrence]
		if !exists || system < 0 || system >= len(e.systemStates) {
			return errors.New("ColliderManager Target lacks its actual System clock")
		}
		frame.previous = e.systemStates[system].previous
		frame.phase = "collision reset candidate"
		frame.first = manager.state.first
		frame.candidate = now
		frame.result = nil
		if frame.first != nil {
			frame.phase = "collision find collision"
			collider, err := operand.planarVirtualReceiver(frame.first)
			if err != nil {
				return err
			}
			data, err = operand.borrow()
			if err != nil {
				return err
			}
			frame.result, err = collider.queryColliderOperand(frame.previous, &frame.candidate, data, frame.index, operand)
			if err != nil {
				return err
			}
		}
		if frame.result != nil {
			frame.phase = "collision apply collision"
			collider, err := operand.planarVirtualReceiver(frame.result)
			if err != nil {
				return err
			}
			data, err = operand.borrow()
			if err != nil {
				return err
			}
			if err := collider.applyColliderOperand(now, data, frame.index, operand); err != nil {
				return err
			}
		} else {
			frame.phase = "collision restore time"
			frame.candidate = frame.previous
		}
		frame.phase = "collision read descriptions"
		data, err = operand.borrow()
		if err != nil {
			return err
		}
		descriptions := data.Descriptions
		frame.phase = "collision validate time"
		if math.Float32bits(frame.candidate)&0x7f800000 == 0x7f800000 {
			return errors.New("ColliderManager candidate FLD exceeds its finite copy profile")
		}
		frame.index = uint16(frame.cursor)
		frame.phase = "collision advance"
		frame.cursor++
		frame.phase = "collision check index"
		if int(frame.index) >= len(descriptions) {
			return fmt.Errorf("ColliderManager LastUpdate store%d exceeds reached Description storage%d", frame.index, len(descriptions))
		}
		descriptions[frame.index].LastUpdate = frame.candidate
		frame.phase = "collision refresh data"
		data, err = operand.borrow()
		if err != nil {
			return err
		}
		if uint16(frame.cursor) >= data.Active {
			frame.phase = "collision finish"
			return nil
		}
	}
}
