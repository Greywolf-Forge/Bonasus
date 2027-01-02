// SPDX-License-Identifier: MIT
package nap

import "errors"

func (m *currentActorManager) bindPhysicalRetainedMulti(s *currentActorSequence, index int, node *plotCurrentAV, propertyRef currentUnitPropertyRef, frame *currentPhysicalSequenceBinding, descriptorString func(*currentSequenceDescriptor, int) (string, bool, error), freshClip bool) error {
	p := s.physical
	block := &p.blocks[index]
	c := block.controller.value.controller
	property := propertyRef.physicalProperty()
	if err := m.admitReboundMulti(s, index, c); err != nil {
		return err
	}
	if err := m.targetPhysicalRetainedMulti(c, node, propertyRef, frame); err != nil {
		return err
	}
	frame.attachedGeneric = true
	manager, err := m.physicalControllerBase()
	if err != nil {
		return err
	}
	if manager == nil {
		return errors.New("physical retained Multi lost its manager header")
	}
	if property == nil && node == manager.target {

		id, err := m.physicalControllerHandle(c)
		if err != nil {
			return err
		}
		if err = m.detachPhysicalSequenceController(node, c, frame); err != nil {
			return err
		}
		if err = setCurrentController(&c.next, manager.next); err != nil {
			return err
		}
		if err = setCurrentController(&manager.next, c); err != nil {
			return err
		}
		managerID, err := m.physicalControllerHandle(manager)
		if err != nil {
			return err
		}
		chain := m.chains[node.source]
		slot := -1
		for j, candidate := range chain {
			if candidate == int32(managerID) {
				slot = j + 1
				break
			}
		}
		if slot < 0 {
			return errors.New("physical retained Multi manager is absent from its traversal chain")
		}
		next := make([]int32, len(chain)+1)
		copy(next, chain[:slot])
		next[slot] = int32(id)
		copy(next[slot+1:], chain[slot:])
		m.chains[node.source] = next
		delete(m.removed, id)
	}

	name, present, err := descriptorString(&p.descriptors[index], 4)
	if err != nil {
		return err
	}
	if freshClip {
		s.clip.blockNames[index][4] = name
	}
	channel, err := physicalRetainedMultiChannel(c, name, present)
	if err != nil {
		return err
	}
	if channel == 0xffff {
		s.bindings[index].miss = bindMultiChannel

		return nil
	}

	if int(channel) >= len(c.multi.blends) {
		return unsupportedCurrent("physical retained Multi lacks its reached inline Blend")
	}
	blend := c.multi.blends[channel]
	if blend == nil || blend.life == nil || blend.life.terminal || blend.life.snapshot ||
		blend.life.kind != "NiBlendTransformInterpolator" {
		return unsupportedCurrent("physical retained Multi reached an invalid typed inline Blend")
	}
	c.clock.Flags |= 0x20
	m.actor.recordSelectController(c)
	if err = block.controller.Set(currentSourceRootReference{controller: c}); err != nil {
		return err
	}
	block.blend = blend
	id, err := m.physicalControllerHandle(c)
	if err != nil {
		return err
	}

	producer := m.controllers[id]
	if producer == nil || !producer.multi || producer.bank != m.currentControllerBank ||
		int(channel) >= len(producer.targets) || producer.targets[channel].blend != blend {
		return unsupportedCurrent("physical retained Multi hit lacks its existing reached producer cell")
	}
	track := s.bindings[index].source
	if track == nil {
		return errors.New("physical retained Multi lost stable controlled-block metadata")
	}
	s.bindings[index] = currentSequenceBinding{controller: producer.source, target: int(channel), producer: producer,
		track: track, source: track, slot: block.blendIndex}
	producer.targets[channel].track = track
	return nil
}

func (m *currentActorManager) admitReboundMulti(s *currentActorSequence, index int, c *currentTimeController) error {
	if m.actor == nil || c == nil {
		return nil
	}
	f := m.actor.physicalRebind
	if f == nil || f.manager != m || f.old == nil || f.old.origin == m.origin {
		return nil
	}
	if c.propertyTarget != nil {
		ref, err := f.old.retainedMultiPropertyReference(c.propertyTarget)
		if err != nil {
			return err
		}
		if ref.physicalProperty() == nil {
			return nil
		}
	} else if c.target == nil || c.target.origin != f.old.origin {
		return nil
	}
	if f.sequence != s || index < 0 || index >= f.savedCount || f.saved[index].value.controller != c ||
		c.target != nil && c.target.replaced || c.life.terminal || c.life.snapshot || c.life.kind != "NiMultiTargetTransformController" ||
		c.multi == nil || (!f.old.physicalMultiConstructed(c) && (!c.loaded || !c.linked)) {
		return unsupportedCurrent("physical Multi transfer requires the live saved body controller")
	}
	oldID, err := f.old.physicalControllerHandle(c)
	if err != nil {
		return err
	}
	if err := c.multi.retainBorrowedBody(f.old, m); err != nil {
		return err
	}
	id := m.physicalCandidateID(c)
	if producer := f.old.controllers[oldID]; producer != nil {
		if !producer.multi || producer.bank != f.old.currentControllerBank || m.controllers[id] != nil {
			return unsupportedCurrent("physical Multi transfer lost its previous execution view")
		}
		delete(f.old.controllers, oldID)
		producer.source, producer.bank = id, m.currentControllerBank
		m.controllers[id] = producer
	}
	return nil
}

func (multi *currentMultiTarget) retainBorrowedBody(old, next *currentActorManager) error {
	if multi.deleting || multi.targetsFreed || len(multi.targets) != int(multi.count) {
		return unsupportedCurrent("physical Multi transfer lost its fixed target array")
	}
	var source *CurrentImport
	for _, target := range multi.targets {
		if target == nil {
			continue
		}
		if target.effectSnapshot || target.effectLifetime == nil || target.effectLifetime.terminal ||
			target.origin == nil || target.origin.tree != next.origin.tree {
			return unsupportedCurrent("physical Multi transfer requires live targets in the actor tree")
		}
		if target.origin != next.origin {
			if source != nil && source != target.origin {
				return unsupportedCurrent("physical Multi has targets in multiple former bodies")
			}
			source = target.origin
		}
	}
	if held := multi.reboundBody; held != nil {
		if held.origin == source {
			return held.root.Borrow().live()
		}
		if source != nil {
			return unsupportedCurrent("physical Multi transfer lost its previous target body")
		}
		if err := held.root.Clear(); err != nil {
			return err
		}
		multi.reboundBody = nil
	}
	if source == nil {
		return nil
	}
	if source != old.origin || !source.tree.valid(old.body) {
		return unsupportedCurrent("physical Multi transfer has no owner for a borrowed target")
	}
	multi.reboundBody = &currentMultiBody{origin: source}
	return multi.reboundBody.root.Set(CurrentAVReference{node: source.tree.nodes[old.body]})
}

func (m *currentActorManager) targetPhysicalRetainedMulti(c *currentTimeController, node *plotCurrentAV, propertyRef currentUnitPropertyRef, frame *currentPhysicalSequenceBinding) error {
	if c == nil || c.life.kind != "NiMultiTargetTransformController" || c.life.terminal || c.life.snapshot || frame == nil {
		return unsupportedCurrent("physical retained Multi SetTarget lacks its live allocation")
	}
	return m.targetPhysicalObject(c, node, propertyRef, frame)
}

func (m *currentActorManager) targetPhysicalObject(c *currentTimeController, node *plotCurrentAV, propertyRef currentUnitPropertyRef, frame *currentPhysicalSequenceBinding) error {
	property := propertyRef.physicalProperty()
	if property != nil {
		node = nil
	}
	if c.target == node && c.propertyTarget == property {
		return nil
	}
	if c.texture != nil {

		c.texture.cached = nil
	}
	if !frame.candidateTemp.value.isNull() {
		return unsupportedCurrent("physical retained Multi SetTarget retains an unfinished self owner")
	}

	id, err := m.physicalControllerHandle(c)
	if err != nil {
		return err
	}
	if err = frame.candidateTemp.Set(currentSourceRootReference{controller: c}); err != nil {
		return err
	}
	if c.propertyTarget != nil {
		if err = m.detachPhysicalSequenceProperty(c, frame); err != nil {
			return err
		}
	} else if c.target != nil {

		owner := m
		if c.target.origin != m.origin && m.actor != nil {
			if f := m.actor.physicalRebind; f != nil && f.manager == m && f.old != nil && f.old.origin == c.target.origin {
				owner = f.old
			}
		}
		if c.target.origin != owner.origin || c.target.replaced {
			return unsupportedCurrent("physical retained controller old Target crossed its body occurrence")
		}
		if err = owner.detachPhysicalSequenceController(c.target, c, frame); err != nil {
			return err
		}
	}

	c.target, c.propertyTarget = node, property
	c.syncPhysicalTextureTarget()
	owner := -1
	var head *currentTimeController
	if property != nil {
		if err = m.validateRetainedMultiProperty(propertyRef); err != nil {
			return err
		}
		owner, head = int(propertyRef.record), property.controller
	} else if node != nil {
		owner, head = node.source, node.controller
	}
	if owner >= 0 {
		chain, err := m.controllerChain(owner)
		if err != nil {
			return err
		}
		seen := make(map[*currentTimeController]bool)
		for next := head; next != nil; next = next.next {
			if next == c {

				return unsupportedCurrent("physical Multi SetTarget retained self in an existing destination chain")
			}
			if seen[next] || next.life.terminal {
				return unsupportedCurrent("physical retained Multi destination has an invalid controller chain")
			}
			seen[next] = true
		}

		if err = setCurrentController(&c.next, head); err != nil {
			return err
		}
		if property != nil {
			err = setCurrentPropertyController(property, c)
		} else {
			err = setCurrentAVController(node, c)
		}
		if err != nil {
			return err
		}
		m.chains[owner] = append([]int32{int32(id)}, chain...)
		delete(m.removed, id)
	}
	if made, exists := m.created[id]; exists {
		made.owner = owner
		m.created[id] = made
	}
	return frame.candidateTemp.Set(currentSourceRootReference{})
}

func physicalRetainedMultiChannel(c *currentTimeController, name string, present bool) (uint16, error) {
	if !present {
		return 0xffff, nil
	}
	if c == nil || c.multi == nil {
		return 0xffff, unsupportedCurrent("physical retained Multi name lookup has no actual array header")
	}
	for index := uint16(0); index < c.multi.count; index++ {
		if int(index) >= len(c.multi.targets) || c.multi.targetsFreed {
			return 0xffff, unsupportedCurrent("physical retained Multi name lookup reached an absent target slot")
		}
		target := c.multi.targets[index]
		if target == nil {
			continue
		}
		if target.effectSnapshot || target.effectLifetime == nil || target.effectLifetime.terminal ||
			target.record == nil || !target.namePresent {
			return 0xffff, unsupportedCurrent("physical retained Multi name lookup lacks its live target C string")
		}
		if sourceCString(target.record.Name) == sourceCString(name) {
			return index, nil
		}
	}
	return 0xffff, nil
}
