// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
	"unsafe"
)

type currentPhysicalSequenceBinding struct {
	multiTemp, detachTemp sequenceControllerSlot
	candidateTemp         sequenceControllerSlot
	sortBlock             currentSequenceBlock
	sortDescriptor        currentSequenceDescriptor
	sortIndex, sortScan   int
	phase                 uint8
	done                  bool
	pendingSingleBlend    *currentBlend
	createdMulti          bool
	attachedGeneric       bool
	multiStage            uint8
}

func physicalSequenceDescriptorCString(d *currentSequenceDescriptor, field int) (currentCStringRead, bool, error) {
	if d != nil && field >= 0 && field < len(d.offsets) && d.offsets[field] != 0xffff {
		if p := d.palette.value.stringPalette; p != nil && !p.postLinked {
			return nil, false, unsupportedCurrent("physical Sequence descriptor precedes Palette PostLink")
		}
	}
	return linkedPhysicalSequenceDescriptorCString(d, field)
}

func linkedPhysicalSequenceDescriptorCString(d *currentSequenceDescriptor, field int) (currentCStringRead, bool, error) {
	if d == nil || field < 0 || field >= len(d.offsets) {
		return nil, false, errors.New("physical Sequence has no descriptor field")
	}
	offset := d.offsets[field]
	if offset == 0xffff {
		return (*currentRawCString)(nil), false, nil
	}
	p := d.palette.value.stringPalette
	if p == nil || p.life.snapshot || p.life.terminal || p.life.retired || !p.loaded || !p.linked || p.buffer == nil || !p.buffer.read || p.buffer.freed {
		return nil, false, unsupportedCurrent("physical Sequence descriptor has no live StringPalette")
	}
	if uint32(offset) >= p.buffer.size || int(offset) >= len(p.buffer.bytes) {
		return nil, false, errors.New("physical Sequence descriptor offset exceeds its actual Palette")
	}
	return currentStringPaletteCString{buffer: p.buffer, offset: uint32(offset)}, true, nil
}

func currentSequenceDescriptorText(value currentCStringRead, present bool, err error) (string, bool, error) {
	if err != nil || !present {
		return "", present, err
	}
	text, err := currentCStringText(value)
	return text, present, err
}

func physicalSequenceDescriptorString(d *currentSequenceDescriptor, field int) (string, bool, error) {
	return currentSequenceDescriptorText(physicalSequenceDescriptorCString(d, field))
}

func linkedPhysicalSequenceDescriptorString(d *currentSequenceDescriptor, field int) (string, bool, error) {
	return currentSequenceDescriptorText(linkedPhysicalSequenceDescriptorCString(d, field))
}

func (m *currentActorManager) bindPhysicalSequence(s *currentActorSequence) error {
	if m == nil || m.origin == nil || s == nil || s.physical == nil || s.physicalSource == nil {
		return errors.New("physical Sequence bind lacks its actual manager/source")
	}
	p := s.physical
	if p.life.terminal || p.life.snapshot || !p.loaded || !p.linked || !p.postLinked {
		return unsupportedCurrent("physical Sequence bind requires its live completed SOURCE")
	}
	s.wire = currentSequenceWire{file: s.physicalSource.File, sequence: s.physicalSource.Sequence}
	return m.bindPhysicalSequenceBody(s, physicalSequenceDescriptorCString, m.actor.admitPhysicalSequenceTransform)
}

func (m *currentActorManager) bindPhysicalSequenceBody(s *currentActorSequence, descriptorCString func(*currentSequenceDescriptor, int) (currentCStringRead, bool, error), prepareTransform func(*trackBinding) error) error {
	descriptorString := func(d *currentSequenceDescriptor, field int) (string, bool, error) {
		return currentSequenceDescriptorText(descriptorCString(d, field))
	}
	p := s.physical
	if s.wire.file == nil || s.wire.sequence == nil {
		return errors.New("physical Sequence bind lost its immutable wire provenance")
	}
	if len(p.blocks) != int(p.count) || len(p.descriptors) != len(p.blocks) {
		return errors.New("physical Sequence lost its controlled-block arrays")
	}
	if p.binding != nil && !p.binding.done {
		return unsupportedCurrent("physical Sequence binding retains an unfinished reached caller frame")
	}
	frame := new(currentPhysicalSequenceBinding)
	p.binding = frame
	freshClip := s.clip == nil
	if freshClip {
		s.clip = &Clip{rig: m.origin.rig, source: s.wire.file,
			sequence: s.wire.sequence, master: m.origin.tree.nodes[m.master].source,
			currentInputs: true, bindings: make([]trackBinding, len(p.blocks)),
			blockNames: make([][5]string, len(p.blocks))}
		s.bindings = make([]currentSequenceBinding, len(p.blocks))
		for j := range s.bindings {
			track := &s.clip.bindings[j]
			s.bindings[j] = currentSequenceBinding{controller: -1, target: -1, track: track, source: track,
				slot: p.blocks[j].blendIndex, unbound: true}
		}
	}
	if len(s.bindings) != len(p.blocks) {
		return errors.New("physical Sequence execution view lost its controlled-block order")
	}
	master := m.origin.tree.nodes[m.master]
	if master.origin != m.origin || master.replaced || master.effectLifetime == nil || master.effectLifetime.terminal {
		return unsupportedCurrent("physical Sequence master is not its live CURRENT body")
	}
	var multi *currentTimeController
	seen := make(map[*currentTimeController]bool)
	for c := master.controller; c != nil; c = c.next {
		if seen[c] || c.life.terminal {
			return unsupportedCurrent("physical Sequence master has an invalid controller chain")
		}
		seen[c] = true
		if c.life.kind == "NiMultiTargetTransformController" {
			multi = c
			break
		}
	}
	if multi == nil {

		count := 0
		for j := range p.descriptors {
			name, _, err := descriptorString(&p.descriptors[j], 2)
			if err != nil {
				return err
			}
			if name == "NiTransformController" {
				count++
			}
		}
		if count != 0 {
			var err error
			multi, err = m.createPhysicalSequenceMulti(master, uint16(count), frame)
			if err != nil {
				return err
			}
		}
	}
	if multi != nil {
		if multi.multi == nil || ((!multi.loaded || !multi.linked) && !m.physicalMultiConstructed(multi)) || len(multi.multi.targets) != int(multi.multi.count) ||
			len(multi.multi.blends) != int(multi.multi.count) {
			return unsupportedCurrent("physical Sequence has no loaded fixed Multi arrays")
		}
		if err := frame.multiTemp.Set(currentSourceRootReference{controller: multi}); err != nil {
			return err
		}
		producer, err := m.physicalMultiProducer(multi)
		if err != nil {
			return err
		}
		for j := range p.blocks {
			kind, _, err := descriptorString(&p.descriptors[j], 2)
			if err != nil {
				return err
			}
			if kind != "NiTransformController" {
				continue
			}
			name, present, err := descriptorCString(&p.descriptors[j], 0)
			if err != nil {
				return err
			}
			if !present {
				continue
			}
			node, object, err := m.physicalSequenceTarget(name)
			if err != nil {
				return err
			}
			if node == nil {
				continue
			}
			if node.origin != m.origin || node.replaced || node.effectLifetime == nil || node.effectLifetime.terminal {
				return unsupportedCurrent("physical Sequence target crossed its live palette")
			}
			slot := -1
			for k, target := range multi.multi.targets {
				if target == node {
					slot = k
					break
				}
			}
			if slot < 0 {
				for k, target := range multi.multi.targets {
					if target == nil {
						slot = k
						break
					}
				}
			}
			if slot < 0 {
				continue
			}
			multi.multi.targets[slot] = node
			producer.targets[slot].object = object
			if err := m.detachPhysicalTransform(node, frame); err != nil {
				return err
			}
			block := &p.blocks[j]
			if err := block.controller.Set(currentSourceRootReference{controller: multi}); err != nil {
				return err
			}
			block.blend = multi.multi.blends[slot]
			block.blend.flags |= 1
			m.actor.recordSelectBlend(block.blend)
			track := s.bindings[j].source
			if track == nil {
				return errors.New("physical Sequence lost stable descriptor metadata")
			}
			s.bindings[j] = currentSequenceBinding{controller: producer.source, target: slot, producer: producer,
				track: track, source: track, slot: block.blendIndex}
			producer.targets[slot].track = track
			if freshClip {

				text := currentPaletteCStringObservation(name)
				s.clip.blockNames[j][0], s.clip.blockNames[j][2] = text, kind
				track.targetName, track.controllerKind = text, kind
			}
		}
		if err := frame.multiTemp.Set(currentSourceRootReference{}); err != nil {
			return err
		}
	}

	for j := range p.blocks {
		block := &p.blocks[j]
		track := s.bindings[j].source
		if track == nil {
			return errors.New("physical Sequence has no controlled-block metadata")
		}
		if freshClip {
			track.physicalInput = block.input.value
			track.sourceInput = currentKFInputIdentity{file: s.wire.file, record: -1}
		} else if track.physicalInput.root() != block.input.value.root() {
			return errors.New("physical Sequence input no longer matches its immutable acquisition metadata")
		}
		if block.input.value.isNull() {
			continue
		}
		aimBound := true
		switch {
		case block.input.value.interpolator != nil:
			input := block.input.value.interpolator
			if freshClip {
				track.sourceInput.record = int32(input.record)
				track.sourceInput.physical = input
			}
			if err := prepareTransform(track); err != nil {
				return err
			}
			if input.lookAt != nil {
				var err error
				aimBound, err = input.bindPhysicalLookAt(func(name *currentRawCString) (*plotCurrentAV, error) {
					node, _, err := m.physicalSequenceRawTarget(name)
					return node, err
				})
				if err != nil {
					return err
				}
				input.projectLookAtTarget(m.origin.tree)
			}
		case block.input.value.scalar != nil:
			input := block.input.value.scalar
			if input.life.terminal || !input.loaded {
				return unsupportedCurrent("physical Sequence has a retired scalar input")
			}
			if freshClip {
				track.sourceInput.record = int32(input.record)
				track.sourceInput.scalar = input
				if input.record < 0 {
					if c := block.controller.value.controller; c != nil && c.morph != nil && c.morph.state.data != nil {
						d := c.morph.state.data
						for target, actual := range d.scalars {
							if actual == input {
								track.sourceInput.record, track.sourceInput.constructed, track.sourceInput.morphTarget = int32(d.record), true, uint32(target)
								break
							}
						}
					}
				}
			}
			if boolTransform, err := currentSequenceBoolTransform(block, track); err != nil {
				return err
			} else if !boolTransform {
				var err error
				if m.actor != nil {
					err = m.actor.admitPhysicalSequenceScalar(track, freshClip)
				} else {
					err = preparePhysicalSequenceScalar(track, freshClip)
				}
				if err != nil {
					return err
				}
			}
		case block.input.value.point3 != nil:
			input := block.input.value.point3
			if freshClip {
				track.sourceInput.record = int32(input.record)
				track.sourceInput.point3 = input
			}
			var err error
			if m.actor != nil {
				err = m.actor.admitPhysicalSequencePoint3(track)
			} else {
				err = preparePhysicalSequencePoint3(track)
			}
			if err != nil {
				return err
			}
		default:
			return unsupportedCurrent("physical Sequence input requires its typed named binder")
		}

		if !aimBound {
			continue
		}
		if block.blend != nil {
			if c := block.controller.value.controller; c != nil && c.multi != nil && block.input.value.interpolator == nil {
				if boolInput, err := currentBoolTransformReceiver(track); err != nil {
					return err
				} else if !boolInput {
					return unsupportedCurrent("physical Multi has an unqualified Transform overload")
				}
			}
			continue
		}
		name, _, err := descriptorCString(&p.descriptors[j], 0)
		if err != nil {
			return err
		}

		node, object, err := m.physicalSequenceTarget(name)
		if err != nil {
			return err
		}
		if node == nil {
			s.bindings[j].unbound = true
			continue
		}
		if node.origin != m.origin || node.replaced {
			return unsupportedCurrent("physical Sequence generic target crossed its palette")
		}
		var names [5]string
		names[0] = currentPaletteCStringObservation(name)

		retainedMulti := block.blend == nil && block.controller.value.controller != nil &&
			block.controller.value.controller.life.kind == "NiMultiTargetTransformController"
		for k := range names {
			if k == 0 || (k == 4 && retainedMulti) {
				continue
			}
			if (k == 3 || k == 4) && isCurrentPhysicalNamedController(names[2]) {

				continue
			}
			name, _, err := descriptorString(&p.descriptors[j], k)
			if err != nil {
				return err
			}
			names[k] = name
		}
		if freshClip {

			s.clip.blockNames[j] = names
			track.targetName, track.propertyKind, track.controllerKind, track.controllerID = names[0], names[1], names[2], names[3]
			if names[2] == "NiGeomMorpherController" && !retainedMulti {
				_, present, err := descriptorString(&p.descriptors[j], 4)
				if err != nil {
					return err
				}
				track.morphName = &currentMorphTargetName{value: names[4], present: present}
			}
		}
		head := node.controller
		var selectedProperty currentUnitPropertyRef
		if _, present, err := descriptorString(&p.descriptors[j], 1); err != nil {
			return err
		} else if present && node.unitProperties != nil {
			for _, ref := range node.unitProperties.local {
				property := ref.physicalProperty()
				if property != nil && property.kind == names[1] {
					if property.terminal {
						return unsupportedCurrent("physical Sequence property is terminal")
					}
					head = property.controller
					selectedProperty = ref
					break
				}
			}
		}
		idPresent := false
		if !isCurrentPhysicalNamedController(names[2]) {
			_, idPresent, err = descriptorString(&p.descriptors[j], 3)
			if err != nil {
				return err
			}
		}
		matched := false
		for c := head; c != nil; c = c.next {
			if c.life.terminal {
				return unsupportedCurrent("physical Sequence generic chain is terminal")
			}
			if c.life.kind != names[2] {
				continue
			}
			descriptorMatch := !idPresent
			if c.life.kind == "NiTextureTransformController" {

				name, err := c.physicalTextureDescriptor()
				if err != nil {
					return err
				}
				descriptorMatch = idPresent && name == names[3]
			} else if c.floatExtra != nil {
				descriptorMatch = c.floatExtra.namePresent == idPresent &&
					(!idPresent || sourceCString(c.floatExtra.name) == sourceCString(names[3]))
			} else if isCurrentPhysicalNamedController(c.life.kind) {
				descriptorMatch, err = c.matchPhysicalNamedIdentifier(func() (currentCStringRead, bool, error) {
					name, present, err := descriptorCString(&p.descriptors[j], 3)
					if err == nil && freshClip {
						observed := currentPaletteCStringObservation(name)
						s.clip.blockNames[j][3], track.controllerID = observed, observed
					}
					return name, present, err
				})
				if err != nil {
					return err
				}
			} else if c.life.kind == "NiLightColorController" {

				descriptorMatch = idPresent && currentLightColorDescriptor(c.colorTarget) == names[3]
			} else if c.life.kind == "NiMaterialColorController" {

				name := currentMaterialColorDescriptor(c.colorTarget)
				present := c.colorTarget&7 <= 3
				descriptorMatch = present == idPresent && (!present || name == names[3])
			}
			if descriptorMatch {
				if retainedMulti {
					name, present, err := descriptorString(&p.descriptors[j], 4)
					if err != nil {
						return err
					}
					if freshClip {
						s.clip.blockNames[j][4] = name
						if c.morph != nil {
							track.morphName = &currentMorphTargetName{value: name, present: present}
						}
					}
				}
				var err error
				if isCurrentPhysicalNamedController(c.life.kind) {
					err = m.bindPhysicalNamedSingle(s, j, c, object, frame, descriptorCString, freshClip)
				} else if c.morph != nil {
					err = m.bindPhysicalMorph(s, j, c, object, frame, descriptorString)
				} else {
					err = m.bindPhysicalSingle(s, j, c, object, frame, descriptorString)
				}
				if err != nil {
					return err
				}
				matched = true
				break
			}
		}
		if matched {
			continue
		}

		candidate := block.controller.value.controller
		var retainedSingle bool
		if candidate != nil && candidate.life.kind == names[2] {
			retainedSingle, err = candidate.checkRetainedSingleTarget(names[0], names[1], selectedProperty)
			if err != nil {
				return err
			}
		}
		if retainedSingle {
			c := candidate
			id := m.physicalCandidateID(c)
			if err := m.targetPhysicalObject(c, node, selectedProperty, frame); err != nil {
				return err
			}
			if m.candidates == nil {
				m.candidates = make(map[currentKFControllerIdentity]int)
			}
			m.candidates[currentKFControllerIdentity{file: s.wire.file, record: int32(c.record)}] = id
			frame.attachedGeneric = true
			if err := m.bindPhysicalSingle(s, j, c, object, frame, descriptorString); err != nil {
				return err
			}
			continue
		}
		if candidate != nil && candidate.morph != nil && names[2] == "NiGeomMorpherController" {
			if err := m.targetPhysicalMorph(s, candidate, node, object, frame); err != nil {
				return err
			}
			if err := m.bindPhysicalMorph(s, j, candidate, object, frame, descriptorString); err != nil {
				return err
			}
			continue
		}
		if retainedMulti {
			if err := m.bindPhysicalRetainedMulti(s, j, node, selectedProperty, frame, descriptorString, freshClip); err != nil {
				return err
			}
			continue
		}
		if !block.controller.value.isNull() {
			return unsupportedCurrent("physical Sequence requires its actual retained candidate SetTarget")
		}
		s.bindings[j].controller, s.bindings[j].target = -1, -1
		s.bindings[j].producer, s.bindings[j].unbound = nil, true
	}
	if frame.createdMulti || frame.attachedGeneric {

		if err := m.recalculateSelectiveStores(m.master, true); err != nil {
			return err
		}
	}
	frame.phase = 1
	if err := sortPhysicalSequenceBlocks(p, s, multi, frame); err != nil {
		return err
	}
	frame.phase, frame.done = 2, true
	return nil
}

func (m *currentActorManager) physicalSequenceTarget(name currentCStringRead) (*plotCurrentAV, int, error) {
	if m.palette == nil {
		return nil, -1, unsupportedCurrent("physical Sequence requires its manager's live AV Palette")
	}
	return m.physicalSequenceTargetResult(m.palette.lookupCString(name))
}

func (m *currentActorManager) physicalSequenceRawTarget(name *currentRawCString) (*plotCurrentAV, int, error) {
	if m.palette == nil {
		return nil, -1, unsupportedCurrent("physical Sequence requires its manager's live AV Palette")
	}
	return m.physicalSequenceTargetResult(m.palette.lookupRawName(name))
}

func (m *currentActorManager) physicalSequenceTargetResult(node *plotCurrentAV, err error) (*plotCurrentAV, int, error) {
	if err != nil || node == nil {
		return node, -1, err
	}
	for object, candidate := range m.origin.tree.nodes {
		if candidate == node {
			return node, object, nil
		}
	}
	return nil, -1, unsupportedCurrent("physical Sequence Palette returned an AV outside its current tree")
}

func (b *currentControllerBank) physicalControllerHandle(c *currentTimeController) (int, error) {
	if b == nil || b.origin == nil || c == nil {
		return -1, errors.New("physical controller handle lacks its body bank")
	}
	found := -1
	for id, made := range b.created {
		if made.physical != c {
			continue
		}
		if found >= 0 || made.kind != c.life.kind {
			return -1, errors.New("physical controller has inconsistent created identities")
		}
		found = id
	}
	if found >= 0 {
		return found, nil
	}
	if c.record < 0 {
		return -1, errors.New("physical controller has no SOURCE record or created identity")
	}
	ref, err := b.origin.ControllerReference(c.record)
	if err != nil {
		return -1, err
	}
	if ref.controller != c {
		return -1, unsupportedCurrent("physical controller record identifies another body occurrence")
	}
	return c.record, nil
}

func (b *currentControllerBank) physicalMultiConstructed(c *currentTimeController) bool {
	if b == nil {
		return false
	}
	for _, made := range b.created {
		if made.kind == "NiMultiTargetTransformController" && made.physical == c {
			return true
		}
	}
	return false
}

func (m *currentActorManager) createPhysicalSequenceMulti(master *plotCurrentAV, count uint16, frame *currentPhysicalSequenceBinding) (*currentTimeController, error) {
	if master == nil || count == 0 || frame == nil || !frame.multiTemp.value.isNull() || !frame.detachTemp.value.isNull() {
		return nil, errors.New("physical Multi constructor lacks its fresh caller frame")
	}
	chain, err := m.controllerChain(master.source)
	if err != nil {
		return nil, err
	}
	c, err := newCurrentTimeController("NiMultiTargetTransformController")
	if err != nil {
		return nil, err
	}
	if err = c.multi.construct(count); err != nil {
		return nil, err
	}
	if err = frame.multiTemp.Set(currentSourceRootReference{controller: c}); err != nil {
		return nil, err
	}
	frame.multiStage = 1
	id := m.nextControllerID()
	if id < 0 || id > math.MaxInt32 {
		return nil, errors.New("physical Multi controller handle exhausted")
	}
	if m.created == nil {
		m.created = make(map[int]currentCreatedController)
	}
	m.created[id] = currentCreatedController{owner: -1, kind: c.life.kind, physical: c}

	if err = frame.detachTemp.Set(currentSourceRootReference{controller: c}); err != nil {
		return nil, err
	}
	frame.multiStage = 2
	c.target = master
	made := m.created[id]
	made.owner = master.source
	m.created[id] = made
	frame.multiStage = 3

	if err = setCurrentController(&c.next, master.controller); err != nil {
		return nil, err
	}
	frame.multiStage = 4
	if err = setCurrentAVController(master, c); err != nil {
		return nil, err
	}
	m.chains[master.source] = append([]int32{int32(id)}, chain...)
	frame.multiStage = 5
	if err = frame.detachTemp.Set(currentSourceRootReference{}); err != nil {
		return nil, err
	}
	frame.multiStage = 6
	c.clock.Flags |= 0x20
	m.actor.recordSelectController(c)
	frame.createdMulti = true
	frame.multiStage = 7
	manager, err := m.physicalControllerBase()
	if err != nil {
		return nil, err
	}
	if manager == nil {
		return nil, errors.New("physical Multi constructor lost its manager header")
	}
	if master == manager.target {

		if err = m.detachPhysicalSequenceController(master, c, frame); err != nil {
			return nil, err
		}
		frame.multiStage = 8
		if err = setCurrentController(&c.next, manager.next); err != nil {
			return nil, err
		}
		frame.multiStage = 9
		if err = setCurrentController(&manager.next, c); err != nil {
			return nil, err
		}
		frame.multiStage = 10
		managerID, err := m.physicalControllerHandle(manager)
		if err != nil {
			return nil, err
		}
		chain := m.chains[master.source]
		slot := -1
		for j, candidate := range chain {
			if candidate == int32(managerID) {
				slot = j + 1
				break
			}
		}
		if slot < 0 {
			return nil, errors.New("physical Multi reached a manager absent from its one traversal bank")
		}
		next := make([]int32, len(chain)+1)
		copy(next, chain[:slot])
		next[slot] = int32(id)
		copy(next[slot+1:], chain[slot:])
		m.chains[master.source] = next
		delete(m.removed, id)
	}
	frame.multiStage = 11
	return c, nil
}

func (m *currentActorManager) physicalMultiProducer(c *currentTimeController) (*currentManagedController, error) {
	id, err := m.physicalControllerHandle(c)
	if err != nil {
		return nil, err
	}
	producer := m.controllers[id]
	if producer == nil {
		producer = &currentManagedController{source: id, bank: m.currentControllerBank, multi: true,
			targets: make([]currentManagedTarget, len(c.multi.targets))}
		m.controllers[id] = producer
	}
	if !producer.multi || producer.bank != m.currentControllerBank || len(producer.targets) != len(c.multi.targets) {
		return nil, errors.New("physical Multi execution view disagrees with its existing controller bank")
	}
	for j, target := range c.multi.targets {
		object := -1
		if target != nil {
			var err error
			object, err = m.origin.RecordObject(target.source)
			if err != nil {
				return nil, err
			}
			if m.origin.tree.nodes[object] != target {
				return nil, unsupportedCurrent("physical Multi target has a foreign body occurrence")
			}
		}
		if c.multi.blends[j] == nil || c.multi.blends[j].life == nil || c.multi.blends[j].life.terminal {
			return nil, unsupportedCurrent("physical Multi lost its live inline Blend")
		}
		producer.targets[j].object, producer.targets[j].blend = object, c.multi.blends[j]
	}
	return producer, nil
}

func (m *currentActorManager) detachPhysicalTransform(node *plotCurrentAV, frame *currentPhysicalSequenceBinding) error {
	for c := node.controller; c != nil; c = c.next {
		if c.life.kind == "NiTransformController" {
			return m.detachPhysicalSequenceController(node, c, frame)
		}
	}
	return nil
}

func (m *currentActorManager) detachPhysicalSequenceController(node *plotCurrentAV, wanted *currentTimeController, frame *currentPhysicalSequenceBinding) error {
	var previous *currentTimeController
	for c := node.controller; c != nil; c = c.next {
		if c != wanted {
			previous = c
			continue
		}
		if _, err := m.controllerChain(node.source); err != nil {
			return err
		}
		id, err := m.physicalControllerHandle(c)
		if err != nil {
			return err
		}
		if err := frame.detachTemp.Set(currentSourceRootReference{controller: c}); err != nil {
			return err
		}
		if previous == nil {
			err = setCurrentAVController(node, c.next)
		} else {
			err = setCurrentController(&previous.next, c.next)
		}
		if err != nil {
			return err
		}
		m.detachController(node.source, int32(id))
		if made, ok := m.created[id]; ok {
			made.owner = -1
			m.created[id] = made
		}
		if err = setCurrentController(&c.next, nil); err != nil {
			return err
		}
		return frame.detachTemp.Set(currentSourceRootReference{})
	}
	return nil
}

func (a *CurrentActor) admitPhysicalSequenceTransform(track *trackBinding) error {
	input := track.physicalInput.interpolator
	if input == nil || input.life.terminal || !input.loaded {
		return unsupportedCurrent("physical Sequence Transform has no live loaded input")
	}
	if input.lookAt != nil {
		return a.admitPhysicalSequenceLookAt(track)
	}
	if input.path != nil {
		return preparePhysicalSequencePath(track)
	}
	if input.compact != nil {
		return a.admitPhysicalSequenceCompact(track, input)
	}
	if input.data != nil && (input.data.life.terminal || !input.data.loaded) {
		return unsupportedCurrent("physical Sequence Transform has no live loaded Data")
	}
	var loaded *currentTransformDataSource
	if input.sampled == nil && input.data != nil {
		key := currentTransformDataIdentity{file: track.sourceInput.file, record: int32(input.data.record)}
		if a.transformData == nil {
			a.transformData = make(currentTransformDataBank)
		}
		loaded = input.data.sequenceProjection()
		a.transformData[key] = loaded
	}
	if err := preparePhysicalSequenceTransform(input, loaded, &a.transformXYZ); err != nil {
		return err
	}
	if a.transforms == nil {
		a.transforms = make(currentKFTransforms)
	}
	a.transforms[track.sourceInput] = input.sampled
	return nil
}

func preparePhysicalSequenceTransform(input *currentTransformInterpolator, loaded *currentTransformDataSource, xyz *currentXYZBank) error {
	if input == nil || input.life.terminal || !input.loaded || input.compact != nil {
		return unsupportedCurrent("ordinary physical Transform preparation requires its live typed input")
	}
	if input.lookAt != nil {
		return unsupportedCurrent("physical LookAt preparation requires its existing typed receiver")
	}
	if input.path != nil {
		return unsupportedCurrent("physical NiPathInterpolator Update is not source-qualified")
	}
	if input.data != nil && (input.data.life.terminal || !input.data.loaded) {
		return unsupportedCurrent("physical Sequence Transform has no live loaded Data")
	}
	if input.sampled != nil {
		if xyz != nil {
			input.sampled.xyz = xyz.linkPhysical(input.sampled.source, input.data)
		}
		return nil
	}
	if input.data != nil && loaded == nil {
		loaded = input.data.sequenceProjection()
	}
	source, err := prepareCurrentModernTransform(int32(input.record), &input.value, loaded)
	if err != nil {
		return err
	}
	source = currentTransformSourceForData(source, input.data)
	if xyz == nil {
		return errors.New("physical Transform preparation lost its XYZ alias context")
	}
	state := &currentTransformState{source: source, value: input.value.Pose, last: input.last, xyz: xyz.linkPhysical(source, input.data)}
	for j, key := range input.keys {
		state.keys[j] = int(key)
	}
	input.sampled = state
	return nil
}

func samplePhysicalSequenceTransform(track *trackBinding, at float32) (KFTransform, bool, error) {
	out := currentBlendInvalidTransform()
	valid, err := samplePhysicalSequenceTransformInto(track, at, &out)
	return out, valid, err
}

func samplePhysicalSequenceTransformInto(track *trackBinding, at float32, out *KFTransform) (bool, error) {
	if track == nil || out == nil {
		return false, errors.New("physical Multi input has no controlled-block metadata or caller output")
	}
	if boolInput, err := currentBoolTransformReceiver(track); boolInput || err != nil {
		return false, err
	}
	input := track.physicalInput.interpolator
	if input == nil || input.life.terminal || !input.loaded || input.sampled == nil {
		return false, unsupportedCurrent("physical Multi input lacks its live owning KF receiver")
	}
	if input.data != nil && input.data.life.terminal {
		return false, unsupportedCurrent("physical Multi reached retired Transform Data")
	}
	return input.sampled.sample(at, out)
}

func copyPhysicalSequenceBlock(to, from *currentSequenceBlock) error {
	if err := to.input.Set(from.input.value.root()); err != nil {
		return err
	}
	if err := to.controller.Set(from.controller.value.root()); err != nil {
		return err
	}
	to.blend, to.blendIndex = from.blend, from.blendIndex
	return nil
}
func copyPhysicalSequenceDescriptor(to, from *currentSequenceDescriptor) error {
	if err := to.palette.Set(from.palette.value.root()); err != nil {
		return err
	}
	to.offsets = from.offsets
	return nil
}

func sortPhysicalSequenceBlocks(p *currentControllerSequence, s *currentActorSequence, c *currentTimeController, frame *currentPhysicalSequenceBinding) error {
	lessEqual := func(left, right *currentBlend) (bool, error) {
		for _, blend := range []*currentBlend{left, right} {
			if blend != nil && (blend.life == nil || blend.life.terminal || blend.life.snapshot) {
				return false, unsupportedCurrent("physical Sequence sort lacks a live Blend allocation")
			}
		}
		return uintptr(unsafe.Pointer(left)) <= uintptr(unsafe.Pointer(right)), nil
	}
	for i := range p.blocks {
		frame.sortIndex, frame.sortScan = i, 0
		if err := copyPhysicalSequenceBlock(&frame.sortBlock, &p.blocks[i]); err != nil {
			return err
		}
		if err := copyPhysicalSequenceDescriptor(&frame.sortDescriptor, &p.descriptors[i]); err != nil {
			return err
		}
		for j := 0; j < i; j++ {
			frame.sortScan = j
			ordered, err := lessEqual(p.blocks[j].blend, frame.sortBlock.blend)
			if err != nil {
				return err
			}
			if ordered {
				continue
			}
			if err := copyPhysicalSequenceBlock(&p.blocks[i], &p.blocks[j]); err != nil {
				return err
			}
			if err := copyPhysicalSequenceDescriptor(&p.descriptors[i], &p.descriptors[j]); err != nil {
				return err
			}
			if err := copyPhysicalSequenceBlock(&p.blocks[j], &frame.sortBlock); err != nil {
				return err
			}
			if err := copyPhysicalSequenceDescriptor(&p.descriptors[j], &frame.sortDescriptor); err != nil {
				return err
			}
			if err := copyPhysicalSequenceBlock(&frame.sortBlock, &p.blocks[i]); err != nil {
				return err
			}
			if err := copyPhysicalSequenceDescriptor(&frame.sortDescriptor, &p.descriptors[i]); err != nil {
				return err
			}
			s.bindings[i], s.bindings[j] = s.bindings[j], s.bindings[i]
		}
		if err := frame.sortDescriptor.palette.Set(currentSourceRootReference{}); err != nil {
			return err
		}
		if err := frame.sortBlock.controller.Set(currentSourceRootReference{}); err != nil {
			return err
		}
		if err := frame.sortBlock.input.Set(currentSourceRootReference{}); err != nil {
			return err
		}
	}
	return nil
}
