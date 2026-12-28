// SPDX-License-Identifier: MIT
package nap

import "slices"

func (m *currentAnimationSnapshot) av(source *plotCurrentAV) *plotCurrentAV {
	if source == nil {
		return nil
	}
	if copy := m.avs[source]; copy != nil {
		return copy
	}
	if m.issue == nil {
		m.issue = unsupportedCurrent("animation snapshot AV reference is outside copied tree allocations")
	}
	return nil
}

func (m *currentAnimationSnapshot) manager(source *currentActorManager) *currentActorManager {
	if source == nil {
		return nil
	}
	if copy := m.managers[source]; copy != nil {
		return copy
	}
	copy := *source
	m.managers[source] = &copy
	copy.source, copy.native, copy.activeVector = nil, nil, currentManagerActiveVector{}
	copy.actor, copy.currentControllerBank = nil, nil
	copy.sequences, copy.sequenceOwners, copy.sequenceNames = nil, nil, nil
	copy.pendingAdd, copy.pendingRemove = nil, nil
	copy.physical = m.controller(source.physical)
	copy.constructTemp = m.sourceSlot(source.constructTemp)
	copy.palette = m.avPalette(source.palette)

	if state := source.source; state != nil {
		frame := *state
		frame.sequenceRecords = slices.Clone(state.sequenceRecords)
		frame.linkTemp.slot = m.sourceSlot(state.linkTemp.slot)
		copy.source = &frame
	}
	if state := source.native; state != nil {
		frame := *state
		frame.copyTemp.slot = m.sourceSlot(state.copyTemp.slot)
		frame.processTemp.slot = m.sourceSlot(state.processTemp.slot)
		copy.native = &frame
	}
	if vector := &source.activeVector; vector.pending != nil {
		if m.issue == nil {
			m.issue = unsupportedCurrent("Manager snapshot reached an unfinished active Sequence append")
		}
	} else if len(vector.cells) != 0 {
		cells := make([]CurrentControllerSequenceSlot, len(vector.cells))
		for index := range vector.cells {
			cells[index].slot = m.sourceSlot(vector.cells[index].slot)
		}
		copy.activeVector = currentManagerActiveVector{cells: cells, count: vector.count,
			retiring: vector.retiring, releaseIndex: vector.releaseIndex}
	}
	if source.authored() {
		for _, slot := range source.sequenceOwners {
			m.sequenceSlot(slot)
		}
	}
	return &copy
}

func (m *currentActorManager) authored() bool { return m.source != nil || m.native != nil }

func (m *currentAnimationSnapshot) completeAuthoredGraphs(origins map[*CurrentImport]*CurrentImport) {
	graph := newCurrentActorGraphCopy(nil, nil, origins, m)
	for pending := true; pending; {
		pending = false
		for original := range m.managers {
			if !m.managerGraphs[original] && original.actor == nil && original.authored() {
				graph.managerCopy(original)
				pending = true
			}
		}
		for original := range m.sequences {
			if original.physical == original && !m.sequenceGraphs[original] && original.manager != nil &&
				original.manager.actor == nil && original.manager.authored() {
				graph.sequenceCopy(&original.currentActorSequence)
				pending = true
			}
		}
	}
}

func (m *currentAnimationSnapshot) avPalette(source *currentPhysicalAVPalette) *currentPhysicalAVPalette {
	if source == nil {
		return nil
	}
	if copy := m.avPalettes[source]; copy != nil {
		return copy
	}
	copy := *source
	m.avPalettes[source] = &copy
	copy.life.references, copy.life.snapshot = 0, true
	copy.scene = m.av(source.scene)
	copy.buckets = slices.Clone(source.buckets)
	for index, entry := range source.buckets {
		copy.buckets[index] = m.paletteEntry(entry)
	}
	return &copy
}

func (m *currentAnimationSnapshot) paletteEntry(source *currentPhysicalAVPaletteEntry) *currentPhysicalAVPaletteEntry {
	if source == nil {
		return nil
	}
	if copy := m.paletteEntries[source]; copy != nil {
		return copy
	}
	copy := *source
	m.paletteEntries[source] = &copy
	copy.key = nil
	copy.value = m.av(source.value)
	copy.next = m.paletteEntry(source.next)
	return &copy
}
