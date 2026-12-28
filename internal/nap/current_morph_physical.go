// SPDX-License-Identifier: MIT
package nap

import "errors"

type currentPhysicalMorphTarget struct {
	vectorsPresent, vectorsFreed bool
	nameFreed, namePending       bool
	vectorKnownBytes             int
	phase                        uint8
}

func newCurrentPhysicalMorphData() *currentMorphData {
	return &currentMorphData{life: &currentAnimationLifetime{kind: "NiMorphData"}, record: -1,
		source: &KFMorphData{}}
}
func (d *currentMorphData) retain() error {
	if d == nil {
		return nil
	}
	if d.life == nil {
		return unsupportedCurrent("MorphData has no physical constructor")
	}
	return d.life.retain()
}
func (d *currentMorphData) release() error {
	if d == nil {
		return nil
	}
	if d.life == nil {
		return unsupportedCurrent("MorphData terminal has no physical constructor")
	}
	return d.life.release(func() error {
		if d.life.phase == 0 {
			d.destroyTarget = len(d.targetLife)
			d.life.phase = 1
		}

		for d.destroyTarget > 0 {
			j := d.destroyTarget - 1
			target := &d.targetLife[j]
			if target.phase == 0 {
				target.vectorsFreed = target.vectorsPresent
				target.phase = 1
			}
			if target.phase == 1 {
				target.nameFreed = d.names[j].present
				target.phase = 2
			}
			if target.phase == 2 {
				if err := d.scalars[j].release(); err != nil {
					return err
				}
				target.phase = 3
			}
			d.destroyTarget--
		}
		d.arrayFreed = d.arrayPresent
		d.life.retired = true
		return nil
	})
}

func (m *currentInlineMorph) physicalGeometry() (*CurrentGeometryData, error) {
	if m == nil || m.physical == nil {
		return nil, errors.New("Morph lacks its physical controller")
	}
	target := m.physical.target
	if target == nil {
		return nil, nil
	}
	if target.record == nil || target.record.Type != "NiTriShape" && target.record.Type != "NiTriStrips" {
		return nil, unsupportedCurrent("physical Morph Target requires its actual Geometry receiver")
	}
	if m.physical.life.snapshot {

		if !target.effectSnapshot || target.geometry != nil || target.shape == nil || target.shape.currentData == nil ||
			!target.shape.currentData.snapshot || target.shape.currentData.current != nil {
			return nil, unsupportedCurrent("Morph snapshot Target lacks its copied GeometryData observation")
		}
		return target.shape.currentData, nil
	}
	if target.effectSnapshot || target.geometry == nil {
		return nil, unsupportedCurrent("live Morph Target lacks its physical Geometry members")
	}
	return target.geometry.data, nil
}

func (m *currentInlineMorph) destroyPhysicalInputs() error {
	if !m.arrayDestroying {
		m.arrayDestroy, m.arrayDestroying = len(m.ownedInputs), true
	}
	for m.arrayDestroy > 0 {
		j := m.arrayDestroy - 1
		if m.inputPending[j] {
			if err := m.ownedInputs[j].Retain(); err != nil {
				return err
			}
			m.inputPending[j] = false
		}
		if err := m.ownedInputs[j].Release(); err != nil {
			return err
		}
		m.arrayDestroy--
	}
	m.ownedInputs, m.inputPending, m.state.inputs = nil, nil, nil
	m.arrayDestroying = false
	return nil
}

func (m *currentInlineMorph) setPhysicalData(data *currentMorphData, fit bool) error {
	if m == nil || m.physical == nil || m.physical.life.terminal || m.physical.life.snapshot {
		return unsupportedCurrent("physical Morph Data store requires its live controller")
	}
	if m.state.data != data {
		if err := m.state.data.release(); err != nil {
			return err
		}
		m.state.data, m.dataPending = data, data != nil
	}
	if m.dataPending {
		if err := data.retain(); err != nil {
			return err
		}
		m.dataPending = false
	}
	if err := m.destroyPhysicalInputs(); err != nil {
		return err
	}
	if data != nil {
		count := int(uint16(data.targetCount))
		m.ownedInputs = make([]CurrentInterpolatorReference, count)
		m.inputPending = make([]bool, count)
		m.state.inputs = make([]currentMorphInput, count)
	}
	if fit {
		geometry, err := m.physicalGeometry()
		if err != nil {
			return err
		}
		return setCurrentMorphBound(geometry, data)
	}
	return nil
}

func (m *currentInlineMorph) setPhysicalInput(slot uint16, input CurrentInterpolatorReference) error {
	if m == nil || m.physical == nil || m.physical.life.terminal || m.physical.life.snapshot {
		return unsupportedCurrent("physical Morph input store requires its live controller")
	}
	if int(slot) >= len(m.ownedInputs) {
		return unsupportedCurrent("physical Morph input slot %d exceeds its actual allocation", slot)
	}
	var view currentMorphInput
	switch {
	case input == (CurrentInterpolatorReference{}):
	case input.scalar != nil && input.scalar.life.kind == "NiFloatInterpolator" && input.blend == nil && input.transform == nil && input.point3 == nil:
		view = input.scalar.floating
	case input.blend != nil && input.blend.life != nil && input.blend.life.kind == "NiBlendFloatInterpolator" && input.scalar == nil && input.transform == nil && input.point3 == nil:
		view = input.blend
	default:
		return unsupportedCurrent("physical Morph input requires its actual typed Float receiver")
	}
	if m.ownedInputs[slot] != input {
		if err := m.ownedInputs[slot].Release(); err != nil {
			return err
		}
		m.ownedInputs[slot], m.state.inputs[slot] = input, view
		m.inputPending[slot] = input != (CurrentInterpolatorReference{})
	}
	if m.inputPending[slot] {
		if err := input.Retain(); err != nil {
			return err
		}
		m.inputPending[slot] = false
	}
	return nil
}

func (m *currentInlineMorph) destroyPhysicalMembers() error {
	if m == nil {
		return nil
	}
	if m.dataPending {
		if err := m.state.data.retain(); err != nil {
			return err
		}
		m.dataPending = false
	}
	if err := m.state.data.release(); err != nil {
		return err
	}
	m.state.data = nil
	return m.destroyPhysicalInputs()
}

func (m *currentInlineMorph) validatePhysical() error {
	if m == nil || m.physical == nil || m.physical.morph != m || m.physical.life.terminal || !m.physical.loaded || !m.physical.linked || !m.linked || m.physical.state == nil {
		return unsupportedCurrent("physical Morph visit requires its completed controller owner")
	}
	snapshot := m.physical.life.snapshot
	if d := m.state.data; d != nil {
		if d.life == nil || d.life.terminal || !d.loaded || d.life.snapshot != snapshot || snapshot && d.life.references != 0 ||
			len(d.inputs) != len(d.scalars) || len(m.ownedInputs) != int(uint16(d.targetCount)) {
			return unsupportedCurrent("physical Morph lost its sole loaded Data/Float owner")
		}
		for j, p := range d.scalars {
			if p == nil {
				if d.inputs[j] != nil {
					return errors.New("physical Morph Data split a NULL Float alias")
				}
				continue
			}
			if p.life.terminal || !p.loaded || p.life.snapshot != snapshot || snapshot && p.life.references != 0 || d.inputs[j] != p.floating {
				return unsupportedCurrent("physical Morph Data lost its actual Float state alias")
			}
		}
	}
	if len(m.ownedInputs) != len(m.state.inputs) {
		return errors.New("physical Morph input array/view mismatch")
	}
	for j, input := range m.ownedInputs {
		switch {
		case input.scalar != nil:
			p := input.scalar
			if p.life.terminal || !p.loaded || p.life.snapshot != snapshot || snapshot && p.life.references != 0 || m.state.inputs[j] != p.floating {
				return unsupportedCurrent("physical Morph slot lost its typed Float owner")
			}
		case input.blend != nil:
			b := input.blend
			if b.life == nil || b.life.terminal || b.life.snapshot != snapshot || snapshot && b.life.references != 0 || m.state.inputs[j] != b {
				return unsupportedCurrent("physical Morph slot lost its typed Blend owner")
			}
		default:
			if input != (CurrentInterpolatorReference{}) || m.state.inputs[j] != nil {
				return unsupportedCurrent("physical Morph slot has no qualified input")
			}
		}
	}
	return nil
}
