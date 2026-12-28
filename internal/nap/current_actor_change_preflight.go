// SPDX-License-Identifier: MIT
package nap

func (a *CurrentActor) requireRetainedSelectGraph(tree *CurrentTree) error {
	if a == nil || tree == nil || a.currentActorManager == nil ||
		a.currentControllerBank == nil || a.origin == nil || a.origin.tree != tree ||
		a.terminal || a.retired || a.physicalRebind != nil || a.advancing ||
		a.physicalBody.pendingRetain || a.physicalKFM.pendingRetain {
		return unsupportedCurrent("Plot Select requires its quiescent live physical Actor")
	}
	if err := validatePhysicalActorBody(a.origin, a.body, a.master); err != nil {
		return err
	}
	m := a.currentActorManager
	header, err := m.physicalControllerBase()
	if err != nil {
		return err
	}
	if m.actor != a || header.life.retired || a.physicalManager.controller != header ||
		m.pendingAdd != nil || m.pendingRemove != nil ||
		m.constructTemp.pendingRetain || !m.constructTemp.value.isNull() {
		return unsupportedCurrent("Plot Select has an incomplete manager owner")
	}
	if err := m.palette.live(); err != nil {
		return err
	}
	if m.palette.life.snapshot {
		return unsupportedCurrent("Plot Select cannot use a detached Palette")
	}

	loaded := make(map[*currentControllerSequence]bool)
	rawNodes := make(map[*currentLoadedSequenceNode]bool)
	for bucket, first := range a.loaded.buckets {
		for node := first; node != nil; node = node.next {
			if rawNodes[node] || int(node.id)%len(a.loaded.buckets) != bucket {
				return unsupportedCurrent("Plot Select has a cyclic or misbucketed loaded table")
			}
			rawNodes[node] = true
			s := node.sequence
			if s == nil || s.physical == nil || s != &s.physical.currentActorSequence ||
				s.physical.physical != s.physical || s.manager != m || s.id != node.id {
				return unsupportedCurrent("Plot Select loaded entry is not its canonical physical Sequence")
			}
			p := s.physical
			if p.life.terminal || p.life.retired || p.life.snapshot ||
				!p.loaded || !p.linked || !p.postLinked || p.blocksFreed || p.descriptorsFreed ||
				len(p.blocks) != int(p.count) || len(p.descriptors) != int(p.count) ||
				p.text.pendingRetain || p.palette.pendingRetain {
				return unsupportedCurrent("Plot Select loaded Sequence is incomplete or retired")
			}
			if frame := p.binding; frame != nil {
				if !frame.done || frame.pendingSingleBlend != nil {
					return unsupportedCurrent("Plot Select loaded Sequence retains an unfinished Bind")
				}
				if frame.multiTemp.occupied() || frame.detachTemp.occupied() || frame.candidateTemp.occupied() ||
					frame.sortBlock.input.occupied() || frame.sortBlock.controller.occupied() || frame.sortDescriptor.palette.occupied() {
					return unsupportedCurrent("Plot Select completed Bind still has an owning temporary")
				}
			}
			for index := range p.blocks {
				if p.blocks[index].input.pendingRetain || p.blocks[index].controller.pendingRetain ||
					p.descriptors[index].palette.pendingRetain {
					return unsupportedCurrent("Plot Select controlled block has a pending owner")
				}
			}
			loaded[p] = false
		}
	}
	if len(rawNodes) != a.loaded.count {
		return unsupportedCurrent("Plot Select loaded count disagrees with its actual chains")
	}
	stable := make(map[*currentTimeController]bool)
	for index, s := range m.sequences {
		if s == nil || s.physical == nil {
			continue
		}
		p := s.physical
		if _, present := loaded[p]; !present {
			continue
		}
		if s != &p.currentActorSequence || s.manager != m ||
			index >= len(m.sequenceOwners) || m.sequenceOwners[index] == nil {
			return unsupportedCurrent("Plot Select loaded Sequence lacks its manager slot")
		}
		owner := &m.sequenceOwners[index].slot
		if owner.pendingRetain || owner.value != (currentSourceRootReference{sequence: p}) {
			return unsupportedCurrent("Plot Select manager slot is not the completed physical owner")
		}
		loaded[p] = true
		for block := range p.blocks {
			slot := &p.blocks[block].controller
			if slot.value.isNull() {
				continue
			}
			c := slot.value.controller
			if c == nil || slot.pendingRetain || slot.value.root() != (currentSourceRootReference{controller: c}) ||
				c.life.terminal || c.life.retired || c.life.snapshot {
				return unsupportedCurrent("Plot Select block is not a live typed controller owner")
			}
			stable[c] = true
		}
	}
	for _, owned := range loaded {
		if !owned {
			return unsupportedCurrent("Plot Select loaded Sequence has no persistent manager owner")
		}
	}

	objects := make(map[*plotCurrentAV]int)
	for id, node := range tree.nodes {
		if node != nil {
			if _, duplicate := objects[node]; duplicate {
				return unsupportedCurrent("Plot Select AV allocation appears at two tree slots")
			}
			objects[node] = id
		}
	}
	chainColor := make(map[*currentTimeController]uint8)
	var visitChain func(*currentTimeController) error
	visitChain = func(c *currentTimeController) error {
		if c == nil || chainColor[c] == 2 {
			return nil
		}
		if chainColor[c] == 1 || c.life.terminal || c.life.retired || c.life.snapshot {
			return unsupportedCurrent("Plot Select has a cyclic or unavailable controller chain")
		}
		chainColor[c] = 1
		if c.life.kind == "NiTransformController" && c.singleBlend != nil {
			b := c.singleBlend
			if b.life == nil || b.life.terminal || b.life.retired || b.life.snapshot || !stable[c] {
				return unsupportedCurrent("Plot Select Single Blend lacks a persistent Sequence block owner")
			}
		}
		if err := visitChain(c.next); err != nil {
			return err
		}
		chainColor[c] = 2
		return nil
	}
	visitAV := func(node *plotCurrentAV) error {
		if _, present := objects[node]; !present {
			return unsupportedCurrent("Plot Select Palette target is outside its actual tree")
		}
		if err := (CurrentAVReference{node: node}).live(); err != nil {
			return err
		}
		if node.effectLifetime == nil || node.effectLifetime.terminal || node.effectLifetime.retired {
			return unsupportedCurrent("Plot Select target has no live physical lifetime")
		}
		return visitChain(node.controller)
	}
	nodeColor := make(map[*plotCurrentAV]uint8)
	var visitSubtree func(*plotCurrentAV) error
	visitSubtree = func(node *plotCurrentAV) error {
		if node == nil || nodeColor[node] == 2 {
			return nil
		}
		if nodeColor[node] == 1 {
			return unsupportedCurrent("Plot Select has a cyclic target subtree")
		}
		if err := visitAV(node); err != nil {
			return err
		}
		nodeColor[node] = 1
		for _, child := range node.children {
			if child < 0 {
				continue
			}
			if !tree.valid(child) {
				return unsupportedCurrent("Plot Select target subtree has an invalid child slot")
			}
			if err := visitSubtree(tree.nodes[child]); err != nil {
				return err
			}
		}
		nodeColor[node] = 2
		return nil
	}
	for _, root := range []*plotCurrentAV{m.palette.scene, tree.nodes[a.body], tree.nodes[a.master]} {
		if err := visitSubtree(root); err != nil {
			return err
		}
	}
	entries := make(map[*currentPhysicalAVPaletteEntry]bool)
	for _, first := range m.palette.buckets {
		for entry := first; entry != nil; entry = entry.next {
			if entries[entry] || entry.keyFreed || entry.nodeFreed {
				return unsupportedCurrent("Plot Select has a cyclic or retired Palette entry")
			}
			entries[entry] = true
			if entry.value != nil {
				if err := visitAV(entry.value); err != nil {
					return err
				}
			}
		}
	}
	if uint64(len(entries)) != uint64(m.palette.count) {
		return unsupportedCurrent("Plot Select Palette count disagrees with its actual entries")
	}
	return nil
}
