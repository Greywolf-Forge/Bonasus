// SPDX-License-Identifier: MIT
package nap

import "errors"

func (m *currentActorManager) targetPhysicalMorph(sequence *currentActorSequence, c *currentTimeController, node *plotCurrentAV, object int, frame *currentPhysicalSequenceBinding) error {
	if c == nil || c.morph == nil || c.life.terminal || c.life.snapshot || !c.loaded || !c.linked ||
		node == nil || node.origin != m.origin || node.geometry == nil || node.record.Type != "NiTriShape" && node.record.Type != "NiTriStrips" {
		return unsupportedCurrent("physical Morph SetTarget requires its live typed candidate and Geometry")
	}
	id := m.physicalCandidateID(c)
	if c.target != node {
		if err := frame.candidateTemp.Set(currentSourceRootReference{controller: c}); err != nil {
			return err
		}
		if old := c.target; old != nil {
			if old.origin != m.origin {
				return unsupportedCurrent("physical Morph SetTarget crosses an unadmitted controller-bank owner")
			}
			if err := m.detachPhysicalSequenceController(old, c, frame); err != nil {
				return err
			}
		}
		c.target = node
		chain, err := m.controllerChain(node.source)
		if err != nil {
			return err
		}
		if err = setCurrentController(&c.next, node.controller); err != nil {
			return err
		}
		if err = setCurrentAVController(node, c); err != nil {
			return err
		}
		m.chains[node.source] = append([]int32{int32(id)}, chain...)
		made := m.created[id]
		made.owner = node.source
		m.created[id] = made
		delete(m.removed, id)
		if node.geometry.data == nil {
			return unsupportedCurrent("physical Morph SetTarget reaches constructor-NULL Geometry Data")
		}
		data := node.geometry.data
		data.maskConsistency(0x0fff, 0x8000)
		if err = frame.candidateTemp.Set(currentSourceRootReference{}); err != nil {
			return err
		}
	}
	if c.morph.state.data != nil {
		if err := setCurrentMorphBound(node.geometry.data, c.morph.state.data); err != nil {
			return err
		}
		c.morph.state.boundTarget = true
	}

	if m.candidates == nil {
		m.candidates = make(map[currentKFControllerIdentity]int)
	}
	m.candidates[currentKFControllerIdentity{file: sequence.wire.file, record: int32(c.record)}] = id
	frame.attachedGeneric = true
	return nil
}

func (m *currentActorManager) bindPhysicalMorph(s *currentActorSequence, index int, c *currentTimeController, object int, frame *currentPhysicalSequenceBinding, descriptorString func(*currentSequenceDescriptor, int) (string, bool, error)) error {
	if c == nil || c.morph == nil {
		return errors.New("physical Morph bind lost its typed body")
	}
	if err := c.morph.validatePhysical(); err != nil {
		return err
	}
	name, present, err := descriptorString(&s.physical.descriptors[index], 4)
	if err != nil {
		return err
	}
	id, err := m.physicalControllerHandle(c)
	if err != nil {
		return err
	}
	producer := m.controllers[id]
	if producer == nil {
		producer = &currentManagedController{source: id, bank: m.currentControllerBank, physical: c,
			targets: make([]currentManagedTarget, len(c.morph.ownedInputs))}
		for j, input := range c.morph.ownedInputs {
			producer.targets[j] = currentManagedTarget{object: object, blend: input.blend}
		}
		m.controllers[id] = producer
	} else if producer.physical != c || producer.multi || len(producer.targets) != len(c.morph.ownedInputs) {
		return errors.New("physical Morph disagrees with its existing canonical producer")
	}
	slot, found, err := currentMorphTargetSlot(c.morph.state.data, currentMorphTargetName{value: name, present: present})
	if err != nil {
		return err
	}
	block := &s.physical.blocks[index]
	track := s.bindings[index].source
	if !found {

		if err := block.controller.Set(currentSourceRootReference{controller: c}); err != nil {
			return err
		}
		s.bindings[index] = currentSequenceBinding{controller: id, target: -1, producer: producer,
			track: track, source: track, slot: block.blendIndex, unbound: true, miss: bindMorphChannel}
		return nil
	}
	if int(slot) >= len(c.morph.ownedInputs) {
		return unsupportedCurrent("physical Morph name exceeds its actual input array")
	}
	blend := c.morph.ownedInputs[slot].blend
	if blend == nil {

		blend, err = newCurrentPhysicalSingleBlend("NiAlphaController")
		if err != nil {
			return err
		}
		frame.pendingSingleBlend = blend
		if err = c.morph.setPhysicalInput(slot, CurrentInterpolatorReference{blend: blend}); err != nil {
			return err
		}
		frame.pendingSingleBlend = nil
	}
	if blend.life == nil || blend.life.kind != "NiBlendFloatInterpolator" || blend.life.terminal || blend.life.snapshot {
		return unsupportedCurrent("physical Morph has no live typed Float Blend")
	}
	c.clock.Flags |= 0x20
	c.morph.clock = c.clock
	if err := block.controller.Set(currentSourceRootReference{controller: c}); err != nil {
		return err
	}
	block.blend = blend
	producer.targets[slot] = currentManagedTarget{object: object, blend: blend, track: track}
	s.bindings[index] = currentSequenceBinding{controller: id, target: int(slot), producer: producer,
		track: track, source: track, slot: block.blendIndex}
	return nil
}

func (m *currentActorManager) physicalCandidateID(c *currentTimeController) int {
	id := -1
	for handle, made := range m.created {
		if made.physical == c {
			id = handle
			break
		}
	}
	if id < 0 {
		id = m.nextControllerID()
		if m.created == nil {
			m.created = make(map[int]currentCreatedController)
		}
		m.created[id] = currentCreatedController{physical: c, kind: c.life.kind, owner: -1}
	}
	return id
}
