// SPDX-License-Identifier: MIT
package nap

func (a *CurrentActor) cloneMorphCandidates(source *CurrentActor, banks map[*currentControllerBank]*currentControllerBank, animation *currentAnimationSnapshot) {
	blends := animation.blends
	inputs := make(map[*currentFloatState]*currentFloatState)
	for identity, old := range source.floats {
		inputs[old] = a.floats[identity]
	}
	dataCopies := make(map[*currentMorphData]*currentMorphData)

	inlineOwners := make(map[*InlinePlayback]*InlinePlayback)
	for old, current := range banks {
		if old.origin != nil && current.origin != nil {
			from, to := old.origin.controls, current.origin.controls
			if from != nil && to != nil && from != to {
				inlineOwners[from] = to
			}
		}
	}
	for old, current := range inlineOwners {
		for record, state := range old.floats {
			inputs[state] = current.floats[record]
		}
		for record, data := range old.morphData {
			copy := current.morphData[record]
			dataCopies[data] = copy
			if data == nil || copy == nil {
				continue
			}
			for index, input := range data.inputs {
				if input != nil && index < len(copy.inputs) {
					inputs[input] = copy.inputs[index]
				}
			}
		}
		for record, control := range old.morphs {
			copy := current.morphs[record]
			if copy == nil {
				continue
			}
			for index, input := range control.state.inputs {
				if state, ok := input.(*currentFloatState); ok && state != nil && index < len(copy.state.inputs) {
					if v, ok := copy.state.inputs[index].(*currentFloatState); ok {
						inputs[state] = v
					}
				}
			}
		}
	}
	cloneFloat := func(old *currentFloatState) *currentFloatState {
		if old == nil {
			return nil
		}
		if copy := inputs[old]; copy != nil {
			return copy
		}
		copy := *old
		copy.compact = old.compact.snapshot(nil)
		inputs[old] = &copy
		return &copy
	}
	cloneData := func(old *currentMorphData) *currentMorphData {
		if old == nil {
			return nil
		}
		if old.life != nil {
			return animation.morphData(old)
		}
		if copy := dataCopies[old]; copy != nil {
			return copy
		}
		copy := *old
		dataCopies[old] = &copy
		copy.weights = append([]float32(nil), old.weights...)
		copy.inputs = make([]*currentFloatState, len(old.inputs))
		for index, input := range old.inputs {
			copy.inputs[index] = cloneFloat(input)
		}
		return &copy
	}
	cloneControl := func(current, old *currentInlineMorph) {
		*current = *old
		current.state.data = cloneData(old.state.data)
		current.state.inputs = make([]currentMorphInput, len(old.state.inputs))
		for index, input := range old.state.inputs {
			switch value := input.(type) {
			case *currentFloatState:
				if value != nil {
					current.state.inputs[index] = cloneFloat(value)
				}
			case *currentBlend:
				if value == nil {
					continue
				}
				copy := blends[value]
				if copy == nil {
					copy = value.clone()
					blends[value] = copy
				}
				current.state.inputs[index] = copy
			}
		}
	}
	for old, current := range inlineOwners {
		for record, control := range old.morphs {
			if control.physical != nil {
				current.morphs[record] = animation.controller(control.physical).morph
				continue
			}
			if copy := current.morphs[record]; copy != nil {
				cloneControl(copy, control)
			}
		}
	}
	candidates := make(map[*currentCreatedMorph]*currentCreatedMorph)
	cloneCandidate := func(old *currentCreatedMorph) *currentCreatedMorph {
		if old == nil {
			return nil
		}
		if copy := candidates[old]; copy != nil {
			return copy
		}
		copy := *old
		candidates[old] = &copy
		cloneControl(&copy.control, &old.control)
		return &copy
	}
	a.morphFiles = make(map[*KFFile]*currentKFMorphFile, len(source.morphFiles))
	for file, old := range source.morphFiles {
		copy := &currentKFMorphFile{data: make(map[int32]*currentMorphData, len(old.data)),
			controllers: make(map[int32]*currentCreatedMorph, len(old.controllers)), issue: old.issue}
		a.morphFiles[file] = copy
		for record, data := range old.data {
			copy.data[record] = cloneData(data)
		}
		for record, controller := range old.controllers {
			copy.controllers[record] = cloneCandidate(controller)
		}
	}
	for _, bank := range banks {
		for id, controller := range bank.created {
			if controller.morph != nil {
				controller.morph = cloneCandidate(controller.morph)
				bank.created[id] = controller
			}
		}
	}
}
