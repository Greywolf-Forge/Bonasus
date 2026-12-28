// SPDX-License-Identifier: MIT
package nap

import "errors"

func (a *currentControllerBank) managedMorph(id int32) (*currentInlineMorph, *inlineState, error) {
	if producer := a.controllers[int(id)]; producer != nil && producer.physical != nil && producer.physical.morph != nil {
		c := producer.physical
		if err := c.morph.validatePhysical(); err != nil {
			return nil, nil, err
		}
		c.morph.clock = c.clock
		return c.morph, c.state, nil
	}
	if made, ok := a.created[int(id)]; ok {
		if made.morph == nil {
			return nil, nil, errors.New("managed Morph lost its physical candidate")
		}
		return &made.morph.control, &made.morph.time, nil
	}
	p := a.origin.controls
	if p == nil || p.morphs[id] == nil {
		return nil, nil, unsupportedCurrent("managed Morph requires its reached model controller Load/Link")
	}
	control := p.morphs[id]
	if control.channel < 0 || control.channel >= len(p.states) {
		return nil, nil, errors.New("managed Morph lost its existing controller clock")
	}
	if control.physical != nil {
		if err := control.validatePhysical(); err != nil {
			return nil, nil, err
		}
		control.clock = control.physical.clock
		return control, control.physical.state, nil
	}
	return control, &p.states[control.channel], nil
}

func (a *currentActorManager) bindMorphTarget(sequence *currentActorSequence, object int, track *trackBinding) (bool, error) {
	if track.morphName == nil || track.controllerID != "" || track.propertyKind != "" {
		return false, unsupportedCurrent("managed Morph requires its typed target-name descriptor")
	}
	node := a.origin.tree.nodes[object]
	if node.record.Type != "NiTriShape" && node.record.Type != "NiTriStrips" {
		return false, unsupportedCurrent("managed Morph SetTarget requires its qualified Geometry target")
	}
	owner := node.source
	chain, err := a.controllerChain(owner)
	if err != nil {
		return false, err
	}
	selected := int32(-1)
	for _, id := range chain {
		if a.controllerKind(id) == "NiGeomMorpherController" && !a.removed[int(id)] {
			selected = id
			break
		}
	}
	attached := false
	candidateTarget := selected < 0
	if selected < 0 {
		producer, err := a.restoreControllerTarget(sequence, track, owner, object, track)
		if err != nil {
			return false, err
		}
		if producer != nil {
			selected, attached = int32(producer.source), true
		}
	}
	if selected < 0 {
		if track.sourceController < -1 {
			return false, errors.New("managed Morph has an invalid serialized candidate")
		}
		if track.sourceController == -1 {
			a.retainUnboundSequenceBinding(sequence, track)
			return false, nil
		}
		key := currentKFControllerIdentity{file: sequence.clip.source, record: track.sourceController}
		retained, err := a.candidateController(key)
		if err != nil {
			return false, err
		}
		if retained != nil {
			if retained.bank != a.currentControllerBank {
				retained, err = a.retargetController(retained, owner, object, track)
				if err != nil {
					return false, err
				}
				attached = true
			}
			existing := retained.source
			selected = int32(existing)
			made := a.created[existing]
			if made.morph == nil || a.controllers[existing] == nil {
				return false, errors.New("managed Morph candidate lost its retained physical handle")
			}
			if made.owner != owner {
				a.detachController(made.owner, selected)
				a.chains[owner] = append([]int32{selected}, chain...)
				made.owner = owner
				a.created[existing] = made
				delete(a.removed, existing)
				attached = true
			}
		} else {
			candidate, err := a.actor.prepareKFMorphCandidate(key.file, key.record)
			if err != nil {
				return false, err
			}
			producer, err := a.createController(owner, "NiGeomMorpherController")
			if err != nil {
				return false, err
			}
			selected = int32(producer.source)
			made := a.created[producer.source]
			made.morph = candidate
			a.created[producer.source] = made
			if a.candidates == nil {
				a.candidates = make(map[currentKFControllerIdentity]int)
			}
			a.candidates[key] = producer.source
			attached = true
		}
	}
	if candidateTarget {
		control, _, err := a.managedMorph(selected)
		if err != nil {
			return attached, err
		}
		control.clock.Target = int32(owner)
		for index := range a.controllers[int(selected)].targets {
			a.controllers[int(selected)].targets[index].object = object
		}
		target, err := a.origin.tree.GeometryData(object)
		if err != nil {
			control.issue = err
			return attached, err
		}
		if attached {

			target.maskConsistency(0x0fff, 0x8000)
		}
		if control.state.data != nil {

			if err := setCurrentMorphBound(target, control.state.data); err != nil {
				control.issue = err
				return attached, err
			}
			control.state.boundTarget = true
		}

		attached = true
	}
	control, _, err := a.managedMorph(selected)
	if err != nil {
		return attached, err
	}
	if control.issue != nil {
		return attached, control.issue
	}
	if !control.linked {
		return attached, unsupportedCurrent("managed Morph lacks its completed physical Link")
	}
	producer := a.controllers[int(selected)]
	if producer == nil {
		producer = &currentManagedController{source: int(selected), bank: a.currentControllerBank}
		a.controllers[int(selected)] = producer
	}
	if producer.targets == nil {
		producer.targets = make([]currentManagedTarget, len(control.state.inputs))
		for index, input := range control.state.inputs {
			producer.targets[index].object = object
			if blend, ok := input.(*currentBlend); ok {
				producer.targets[index].blend = blend
			}
		}
	}
	slot, found, err := currentMorphTargetSlot(control.state.data, *track.morphName)
	if err != nil {
		return attached, err
	}
	if !found {
		a.retainUnboundSequenceBinding(sequence, track)
		for index := range sequence.bindings {
			binding := &sequence.bindings[index]
			if binding.unbound && (binding.source == track || binding.source == nil && binding.track == track) {

				binding.controller = int(selected)
				binding.producer = producer
				binding.controllerRetained = true
			}
		}
		return attached, nil
	}
	if int(slot) >= len(control.state.inputs) || int(slot) >= len(producer.targets) {
		return attached, unsupportedCurrent("managed Morph name selects a missing physical input-array slot")
	}

	binding := a.ensureTarget(producer, int(slot), object, track)
	if err := control.state.setInput(slot, producer.targets[slot].blend); err != nil {
		return attached, err
	}
	control.clock.Flags |= 0x20
	a.retainSequenceBinding(sequence, binding)
	delete(a.origin.controllerIssues, selected)
	return attached, nil
}

func (a *currentControllerBank) sampleManagedMorph(id int32, caller float32) error {
	control, clock, err := a.managedMorph(id)
	if err != nil {
		return err
	}
	if control.issue != nil {
		return control.issue
	}
	return control.state.updateTime(clock, control.clock, caller, a.origin.tree.clock, control.always)
}

func (a *currentControllerBank) deformManagedMorph(id int32) error {
	control, clock, err := a.managedMorph(id)
	if err != nil {
		return err
	}
	return a.origin.deformMorphControl(control, clock.scaled, func(blend *currentBlend, at float32) (float32, bool, error) {
		return blend.sampleFloat(at, a.sampleSequenceFloat)
	})
}
