// SPDX-License-Identifier: MIT
package nap

import "slices"

func (m *currentAnimationSnapshot) morphData(d *currentMorphData) *currentMorphData {
	if d == nil {
		return nil
	}
	if copy := m.morphDataCopies[d]; copy != nil {
		return copy
	}
	if d.life == nil {
		if m.issue == nil {
			m.issue = unsupportedCurrent("physical Morph snapshot reached a logical Data owner")
		}
		return nil
	}
	v := *d
	m.morphDataCopies[d] = &v
	life := *d.life
	life.references, life.snapshot = 0, true
	v.life = &life
	v.weights, v.names = slices.Clone(d.weights), slices.Clone(d.names)
	v.targetLife = slices.Clone(d.targetLife)
	if d.pendingKeys != nil {
		pending := *d.pendingKeys
		v.pendingKeys = &pending
	}
	if d.pendingVectors != nil {
		pending := *d.pendingVectors
		pending.values = slices.Clone(d.pendingVectors.values)
		v.pendingVectors = &pending
	}
	if d.source != nil {
		source := *d.source
		source.Targets = slices.Clone(d.source.Targets)
		for j := range source.Targets {
			source.Targets[j].Vectors = slices.Clone(d.source.Targets[j].Vectors)
			source.Targets[j].Keys.Keys = slices.Clone(d.source.Targets[j].Keys.Keys)
		}
		v.source = &source
	}
	v.scalars = make([]*currentScalarInterpolator, len(d.scalars))
	v.inputs = make([]*currentFloatState, len(d.inputs))
	for j, p := range d.scalars {
		v.scalars[j] = m.scalar(p)
		if v.scalars[j] != nil {
			v.inputs[j] = v.scalars[j].floating
		}
	}
	return &v
}

func (m *currentAnimationSnapshot) morphController(old *currentInlineMorph, controller *currentTimeController) *currentInlineMorph {
	if old == nil {
		return nil
	}
	v := *old
	v.physical = controller
	v.state.data = m.morphData(old.state.data)
	v.inputRefs, v.inputPending = slices.Clone(old.inputRefs), slices.Clone(old.inputPending)
	v.ownedInputs = make([]CurrentInterpolatorReference, len(old.ownedInputs))
	v.state.inputs = make([]currentMorphInput, len(old.state.inputs))
	for j, ref := range old.ownedInputs {
		copy := CurrentInterpolatorReference{scalar: m.scalar(ref.scalar), blend: m.blend(ref.blend),
			transform: m.input(ref.transform), point3: m.point3(ref.point3)}
		v.ownedInputs[j] = copy
		if copy.scalar != nil {
			v.state.inputs[j] = copy.scalar.floating
		}
		if copy.blend != nil {
			v.state.inputs[j] = copy.blend
		}
	}
	return &v
}
