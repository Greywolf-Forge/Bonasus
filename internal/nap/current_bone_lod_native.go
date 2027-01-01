// SPDX-License-Identifier: MIT
package nap

func (c *nativeInlineCopy) processBoneLOD(source *currentTimeController) error {
	fresh := c.controllerCopies[source]
	if fresh == nil || fresh.boneLOD == nil || c.source == nil || c.target == nil || c.skins == nil {
		return unsupportedCurrent("native BoneLOD Process lacks its common AV/Skin clone context")
	}
	b := fresh.boneLOD
	if b.nativeStarted {
		return unsupportedCurrent("native BoneLOD Process prefix cannot be replayed")
	}
	b.nativeStarted = true
	clone := currentBoneLODClone[*plotCurrentAV, CurrentSkinSlot]{
		mapAV: func(node *plotCurrentAV) (*plotCurrentAV, bool, error) {
			if node == nil {
				return nil, false, nil
			}

			for old, id := range c.objectCopies {
				if old < 0 || old >= len(c.source.tree.nodes) || c.source.tree.nodes[old] != node {
					continue
				}
				if !c.target.tree.valid(id) {
					return nil, false, unsupportedCurrent("native BoneLOD map has no reached AV allocation")
				}
				return c.target.tree.nodes[id], true, nil
			}
			return nil, false, nil
		},
		cloneSkin: func(slot CurrentSkinSlot) (CurrentSkinSlot, error) {
			if slot.pendingRetain || slot.released {
				return CurrentSkinSlot{}, unsupportedCurrent("native BoneLOD Skin source has an unfinished owner")
			}
			old := slot.state

			value, _, err := nativeCurrentSkin(old, c.source.tree, c.target, c.objectCopies, func(copy *currentSkinState) {
				c.skins.copied[old.identity] = copy
				if c.target.tree.skins == nil {
					c.target.tree.skins = make(map[*CurrentSkinInstance]*currentSkinState)
				}
				c.target.tree.skins[copy.identity] = copy
			})
			if err != nil {
				return CurrentSkinSlot{}, err
			}
			if c.target.tree.skins == nil {
				c.target.tree.skins = make(map[*CurrentSkinInstance]*currentSkinState)
			}
			c.target.tree.skins[value.identity] = value
			return CurrentSkinSlot{state: value}, nil
		},
		processSkin: func(slot CurrentSkinSlot) error {
			if slot.state == nil || slot.state.current == nil {
				return unsupportedCurrent("native BoneLOD Skin+28 lacks its physical source")
			}

			c.processed[slot.state] = true
			value := c.skins.copied[slot.state.identity]
			if value == nil {
				value = slot.state
			}
			c.skins.reached[slot.state.identity] = value.identity
			return nil
		},
		postLink: func() error {
			b.tailCount = uint32(len(b.state.tail))
			return b.postLink()
		},
	}
	err := source.boneLOD.state.processNativeClone(b.state, clone, currentPhysicalBoneLODMemory())

	b.tailCount = uint32(len(b.state.tail))
	b.nativeDone = err == nil
	return err
}

func (m *currentAnimationSnapshot) boneLOD(source *currentPhysicalBoneLOD) *currentPhysicalBoneLOD {
	if source == nil {
		return nil
	}
	out := *source
	state, err := source.state.snapshot(func(node *plotCurrentAV) (*plotCurrentAV, error) {

		if m.avs[node] == nil && releasedBoneLODShape(node) {
			return node, m.issue
		}
		value := m.av(node)
		return value, m.issue
	}, func(slot CurrentSkinSlot) (CurrentSkinSlot, error) {
		if slot.state == nil {
			return slot, nil
		}
		value := m.skins[slot.state.identity]
		if value == nil {
			return CurrentSkinSlot{}, unsupportedCurrent("BoneLOD snapshot Skin is outside the existing out.skins bank")
		}

		slot.state = value
		return slot, nil
	})
	if err != nil {
		if m.issue == nil {
			m.issue = err
		}
		return nil
	}
	out.state = state
	return &out
}
