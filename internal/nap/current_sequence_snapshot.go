// SPDX-License-Identifier: MIT
package nap

import "slices"

func (m *currentAnimationSnapshot) sourceReference(source currentSourceRootReference) currentSourceRootReference {
	if source.av != nil || source.property != nil || source.geometryData != nil || source.skin != nil || source.skinData != nil || source.skinPartition != nil {
		if m.issue == nil {
			m.issue = unsupportedCurrent("animation snapshot reached a non-animation native owner")
		}
		return currentSourceRootReference{}
	}
	return currentSourceRootReference{
		sequence: m.sequence(source.sequence), stringPalette: m.palette(source.stringPalette),
		controller: m.controller(source.controller), interpolator: m.input(source.interpolator), point3: m.point3(source.point3),
		transformData: m.transformData(source.transformData), morphData: m.morphData(source.morphData), scalar: m.scalar(source.scalar), blend: m.blend(source.blend),
		compactData: m.compacts.cloneData(source.compactData), compactBasis: m.compacts.cloneBasis(source.compactBasis),
		keyData: m.keyData.Reference(CurrentKeyDataReference{data: source.keyData}).data,
		extra:   snapshotCurrentExtra(source.extra, m.extras),
	}
}

func (m *currentAnimationSnapshot) sourceSlot(source currentSourceRootSlot) currentSourceRootSlot {
	return currentSourceRootSlot{value: m.sourceReference(source.value), pendingRetain: source.pendingRetain}
}

func (m *currentAnimationSnapshot) sequenceSlot(source *CurrentControllerSequenceSlot) *CurrentControllerSequenceSlot {
	if source == nil {
		return nil
	}
	if copy := m.sequenceSlots[source]; copy != nil {
		return copy
	}
	copy := new(CurrentControllerSequenceSlot)
	m.sequenceSlots[source] = copy
	copy.slot = m.sourceSlot(source.slot)
	return copy
}

func (m *currentAnimationSnapshot) sequenceInput(source currentSequenceReference) currentSequenceReference {
	return sequenceReference(m.sourceReference(source.root()))
}

func (m *currentAnimationSnapshot) sequenceBlock(source currentSequenceBlock) currentSequenceBlock {
	copy := source
	copy.input, copy.controller = source.input.snapshot(m), source.controller.snapshot(m)
	copy.blend = m.blend(source.blend)
	return copy
}

func (m *currentAnimationSnapshot) sequenceDescriptor(source currentSequenceDescriptor) currentSequenceDescriptor {
	copy := source
	copy.palette = source.palette.snapshot(m)
	return copy
}

func (m *currentAnimationSnapshot) sequence(source *currentControllerSequence) *currentControllerSequence {
	if source == nil {
		return nil
	}
	if copy := m.sequences[source]; copy != nil {
		return copy
	}
	copy := *source
	copy.nameOwner, copy.targetNameOwner = currentNameOwner{}, currentNameOwner{}
	m.sequences[source] = &copy
	copy.life.references, copy.life.snapshot = 0, true

	copy.currentActorSequence = currentActorSequence{physical: &copy}
	copy.blocks = slices.Clone(source.blocks)
	for index, block := range source.blocks {
		copy.blocks[index] = m.sequenceBlock(block)
	}
	copy.descriptors = slices.Clone(source.descriptors)
	for index, descriptor := range source.descriptors {
		copy.descriptors[index] = m.sequenceDescriptor(descriptor)
	}
	copy.legacy = m.legacySequence(source.legacy)
	copy.text, copy.palette = m.sourceSlot(source.text), source.palette.snapshot(m)
	copy.sourceManager = m.sourceReference(source.sourceManager)
	copy.reference = m.sequence(source.reference)
	if source.binding != nil {
		frame := *source.binding
		frame.multiTemp, frame.detachTemp = source.binding.multiTemp.snapshot(m), source.binding.detachTemp.snapshot(m)
		frame.candidateTemp = source.binding.candidateTemp.snapshot(m)
		frame.sortBlock = m.sequenceBlock(source.binding.sortBlock)
		frame.pendingSingleBlend = m.blend(source.binding.pendingSingleBlend)
		frame.sortDescriptor = m.sequenceDescriptor(source.binding.sortDescriptor)
		copy.binding = &frame
	}
	return &copy
}

func (m *currentAnimationSnapshot) palette(source *currentStringPalette) *currentStringPalette {
	if source == nil {
		return nil
	}
	if copy := m.palettes[source]; copy != nil {
		return copy
	}
	copy := *source
	m.palettes[source] = &copy
	copy.life.references, copy.life.snapshot = 0, true
	if source.buffer != nil {
		buffer := m.paletteBuffers[source.buffer]
		if buffer == nil {
			value := *source.buffer
			value.bytes = slices.Clone(source.buffer.bytes)
			buffer = &value
			m.paletteBuffers[source.buffer] = buffer
		}
		copy.buffer = buffer
	}
	return &copy
}

func (m *currentAnimationSnapshot) kfSource(source *CurrentKFSource) *CurrentKFSource {
	if source == nil {
		return nil
	}
	if source.pending != nil {
		m.issue = unsupportedCurrent("snapshot requires a completed KF acquisition, not its live native frame")
		return nil
	}
	if copy := m.kfSources[source]; copy != nil {
		return copy
	}
	copy := *source
	m.kfSources[source] = &copy
	copy.root = m.sequenceSlot(source.root)
	return &copy
}

func (m *currentAnimationSnapshot) inputIdentity(source currentKFInputIdentity) currentKFInputIdentity {
	source.physical = m.input(source.physical)
	source.scalar = m.scalar(source.scalar)
	source.point3 = m.point3(source.point3)
	return source
}

func (m *currentAnimationSnapshot) track(source *trackBinding) *trackBinding {
	if source == nil {
		return nil
	}
	if copy := m.tracks[source]; copy != nil {
		return copy
	}
	if source.physicalInput.isNull() && source.sourceInput.physical == nil && source.sourceInput.scalar == nil && source.sourceInput.point3 == nil {
		return source
	}
	copy := *source
	m.tracks[source] = &copy
	copy.physicalInput = m.sequenceInput(source.physicalInput)
	copy.sourceInput = m.inputIdentity(source.sourceInput)
	rebaseSnapshotScalarTrack(source, &copy)
	return &copy
}

func (m *currentAnimationSnapshot) clip(source *Clip) *Clip {
	if source == nil {
		return nil
	}
	if copy := m.clips[source]; copy != nil {
		return copy
	}
	copy := *source
	m.clips[source] = &copy
	copy.bindings = slices.Clone(source.bindings)

	for index := range source.bindings {
		m.tracks[&source.bindings[index]] = &copy.bindings[index]
	}
	for index := range source.bindings {
		copy.bindings[index].physicalInput = m.sequenceInput(source.bindings[index].physicalInput)
		copy.bindings[index].sourceInput = m.inputIdentity(source.bindings[index].sourceInput)
		rebaseSnapshotScalarTrack(&source.bindings[index], &copy.bindings[index])
	}
	return &copy
}

func (m *currentAnimationSnapshot) prepareActorTracks(actors []*CurrentActor, heads ...*currentActorManager) {
	sequences := make(map[*currentActorSequence]bool)
	managers := make(map[*currentActorManager]bool)
	var sequence func(*currentActorSequence)
	var manager func(*currentActorManager)
	sequence = func(s *currentActorSequence) {
		if s == nil || sequences[s] {
			return
		}
		sequences[s] = true
		if s.physical != nil {
			m.clip(s.clip)
		}
		sequence(s.link)
		manager(s.manager)
	}
	manager = func(v *currentActorManager) {
		if v == nil || managers[v] {
			return
		}
		managers[v] = true
		for _, s := range v.sequences {
			sequence(s)
		}
		for _, slot := range v.sequenceOwners {
			if p := slot.Borrow().sequence; p != nil {
				sequence(&p.currentActorSequence)
			}
		}
		if v.pendingAdd != nil {
			sequence(v.pendingAdd.sequence)
		}
		if v.pendingRemove != nil {
			sequence(v.pendingRemove.sequence)
		}
	}
	for _, head := range heads {
		manager(head)
	}
	for _, actor := range actors {
		if actor == nil {
			continue
		}
		sequence(&actor.currentActorSequence)
		manager(actor.currentActorManager)
		for node := actor.loaded.first(); node != nil; node = actor.loaded.next(node) {
			sequence(node.sequence)
		}
		if frame := actor.physicalRebind; frame != nil {
			manager(frame.old)
			manager(frame.manager)
			sequence(frame.sequence)
		}
	}
}
