// SPDX-License-Identifier: MIT
package nap

import "slices"

func (m *currentAnimationSnapshot) kfmTool(source *currentKFMTool) *currentKFMTool {
	if source == nil {
		return nil
	}
	if out := m.kfmTools[source]; out != nil {
		return out
	}
	out := *source
	m.kfmTools[source] = &out
	out.life.references, out.life.snapshot = 0, true
	out.basePath, out.resourcePath = m.kfmString(source.basePath), m.kfmString(source.resourcePath)
	out.model, out.master = m.kfmString(source.model), m.kfmString(source.master)
	out.resourceQuery = m.kfmResourceQuery(source.resourceQuery)
	out.actions = snapshotCurrentKFMMap(source.actions, m.kfmActionEntries, m.kfmAction)
	out.groups = snapshotCurrentKFMMap(source.groups, m.kfmGroupEntries, m.kfmGroup)
	for index, value := range source.defaults {
		out.defaults[index] = m.kfmTransition(value)
	}
	out.actionCursor = snapshotCurrentKFMEntry(source.actionCursor, m.kfmActionEntries, m.kfmAction)
	out.actionPending = m.kfmAction(source.actionPending)
	out.groupCursor = snapshotCurrentKFMEntry(source.groupCursor, m.kfmGroupEntries, m.kfmGroup)
	out.groupPending = m.kfmGroup(source.groupPending)
	out.load = m.kfmLoadFrame(source.load)
	if source.load != nil && source.definition == source.load.metadata {
		out.definition = m.kfmBinaryMetadata(source.definition)
	}
	return &out
}

func snapshotCurrentKFMMap[T any](source currentKFMMap[T], memo map[*currentKFMMapEntry[T]]*currentKFMMapEntry[T], payload func(*T) *T) currentKFMMap[T] {
	out := source
	for index, entry := range source.buckets {
		out.buckets[index] = snapshotCurrentKFMEntry(entry, memo, payload)
	}
	return out
}

func snapshotCurrentKFMEntry[T any](source *currentKFMMapEntry[T], memo map[*currentKFMMapEntry[T]]*currentKFMMapEntry[T], payload func(*T) *T) *currentKFMMapEntry[T] {
	if source == nil {
		return nil
	}
	if out := memo[source]; out != nil {
		return out
	}
	out := *source
	memo[source] = &out
	out.next = snapshotCurrentKFMEntry(source.next, memo, payload)
	out.value = payload(source.value)
	return &out
}

func (m *currentAnimationSnapshot) kfmAction(source *currentKFMAction) *currentKFMAction {
	if source == nil {
		return nil
	}
	if out := m.kfmActions[source]; out != nil {
		return out
	}
	out := *source
	m.kfmActions[source] = &out
	out.file = m.kfmString(source.file)
	out.transitions = snapshotCurrentKFMMap(source.transitions, m.kfmTransitionEntries, m.kfmTransition)
	out.cursor = snapshotCurrentKFMEntry(source.cursor, m.kfmTransitionEntries, m.kfmTransition)
	out.pending = m.kfmTransition(source.pending)
	return &out
}

func (m *currentAnimationSnapshot) kfmTransition(source *currentKFMTransition) *currentKFMTransition {
	if source == nil {
		return nil
	}
	if out := m.kfmTransitions[source]; out != nil {
		return out
	}
	out := *source
	m.kfmTransitions[source] = &out
	out.pairs = slices.Clone(source.pairs)
	for index, pair := range source.pairs {
		out.pairs[index] = m.kfmTextPair(pair)
	}
	out.chains = slices.Clone(source.chains)
	return &out
}

func (m *currentAnimationSnapshot) kfmTextPair(source *currentKFMTextPair) *currentKFMTextPair {
	if source == nil {
		return nil
	}
	if out := m.kfmTextPairs[source]; out != nil {
		return out
	}
	out := *source
	m.kfmTextPairs[source] = &out
	out.first, out.second = m.kfmString(source.first), m.kfmString(source.second)
	return &out
}

func (m *currentAnimationSnapshot) kfmGroup(source *currentKFMGroup) *currentKFMGroup {
	if source == nil {
		return nil
	}
	if out := m.kfmGroups[source]; out != nil {
		return out
	}
	out := *source
	m.kfmGroups[source] = &out
	out.name = m.kfmString(source.name)
	return &out
}

func (m *currentAnimationSnapshot) kfmLoadFrame(source *currentKFMBinaryFrame) *currentKFMBinaryFrame {
	if source == nil {
		return nil
	}
	if out := m.kfmLoadFrames[source]; out != nil {
		return out
	}
	out := *source
	m.kfmLoadFrames[source] = &out
	out.tool = m.kfmTool(source.tool)
	if source.reader != nil {
		reader := *source.reader
		out.reader = &reader
	}
	out.metadata = m.kfmBinaryMetadata(source.metadata)
	out.action = m.kfmAction(source.action)
	out.transition = m.kfmTransition(source.transition)
	out.pair = m.kfmTextPair(source.pair)
	out.stringStorage = slices.Clone(source.stringStorage)
	if source.rawName != nil {
		name := *source.rawName
		name.storage = slices.Clone(source.rawName.storage)
		out.rawName = &name
	}
	return &out
}

func (m *currentAnimationSnapshot) kfmBinaryMetadata(source *KFMManager) *KFMManager {
	if source == nil {
		return nil
	}
	if out := m.kfmMetadata[source]; out != nil {
		return out
	}
	out := *source
	m.kfmMetadata[source] = &out
	if source.ByteOrder != nil {
		order := *source.ByteOrder
		out.ByteOrder = &order
	}
	out.Sequences = slices.Clone(source.Sequences)
	for index, action := range source.Sequences {
		out.Sequences[index].Transitions = slices.Clone(action.Transitions)
		for edgeIndex, edge := range action.Transitions {
			out.Sequences[index].Transitions[edgeIndex].TextPairs = slices.Clone(edge.TextPairs)
			out.Sequences[index].Transitions[edgeIndex].Records = slices.Clone(edge.Records)
		}
	}
	return &out
}

func (m *currentAnimationSnapshot) kfmString(source currentKFMString) currentKFMString {
	source.buffer = m.kfmResourceBuffer(source.buffer)
	source.name = currentNameOwner{}
	source.snapshot = true
	return source
}

func (m *currentAnimationSnapshot) kfmResourceBuffer(source *currentKFMResourceBuffer) *currentKFMResourceBuffer {
	if source == nil {
		return nil
	}
	if out := m.kfmResourceBuffers[source]; out != nil {
		return out
	}
	out := *source
	m.kfmResourceBuffers[source] = &out
	out.storage = slices.Clone(source.storage)
	return &out
}

func (m *currentAnimationSnapshot) kfmResourceQuery(source *currentKFMResourceQuery) *currentKFMResourceQuery {
	if source == nil {
		return nil
	}
	if out := m.kfmResourceQueries[source]; out != nil {
		return out
	}
	out := *source
	m.kfmResourceQueries[source] = &out
	out.tool = m.kfmTool(source.tool)
	out.action = m.kfmAction(source.action)
	out.allocation = m.kfmResourceBuffer(source.allocation)
	return &out
}
