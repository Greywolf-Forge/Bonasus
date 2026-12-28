// SPDX-License-Identifier: MIT
package nap

import "slices"

func (m *currentAnimationSnapshot) multiTarget(source *currentMultiTarget) *currentMultiTarget {
	if source == nil {
		return nil
	}
	out := *source
	out.reboundBody = nil
	out.targets = slices.Clone(source.targets)
	out.blends = slices.Clone(source.blends)
	for j, b := range source.blends {
		out.blends[j] = m.blend(b)
	}
	return &out
}

func (m *currentAnimationSnapshot) blend(source *currentBlend) *currentBlend {
	if source == nil {
		return nil
	}
	if copy := m.blends[source]; copy != nil {
		return copy
	}
	out := source.clone()
	m.blends[source] = out
	m.rebaseBlend(source, out)
	return out
}

func (m *currentAnimationSnapshot) rebaseBlend(source, out *currentBlend) {
	out.cached = m.input(source.cached)
	out.cachedScalar = m.scalar(source.cachedScalar)
	out.cachedPoint3 = m.point3(source.cachedPoint3)
	for index := range source.slots {
		out.slots[index].track = m.track(source.slots[index].track)
		out.slots[index].physicalInput = source.slots[index].physicalInput.snapshot(m)
	}
	if source.attachment != nil {
		out.attachment.track = m.track(source.attachment.track)
	}
	if source.removal != nil {
		out.removal.local = m.sourceSlot(source.removal.local)
		out.removal.result = m.sourceSlot(source.removal.result)
	}
}

func rebaseSnapshotMultiTargets(source, copy *currentMultiTarget, oldTree, newTree *CurrentTree) {
	if source == nil {
		return
	}
	for j, target := range source.targets {
		copy.targets[j] = nil
		if target == nil {
			continue
		}
		if id := slices.Index(oldTree.nodes, target); id >= 0 {
			copy.targets[j] = newTree.nodes[id]
		}
	}
}
