// SPDX-License-Identifier: MIT
package nap

import "slices"

func (p *currentTransformInterpolator) snapshotLookAt(source *currentTransformInterpolator, m *currentAnimationSnapshot) {
	body := *source.lookAt
	p.lookAt = &body
	body.state.physical = p
	body.ownedName = slices.Clone(source.lookAt.ownedName)
	body.rawName = nil
	for j, slot := range source.lookAt.children {
		body.children[j] = m.sourceSlot(slot)
	}
	body.aim = nil
	if aim := source.lookAt.aim; aim != nil {
		body.aim = m.avs[aim]
		if body.aim == nil {
			body.snapshotAimMissing = true
			if m.issue == nil {
				m.issue = unsupportedCurrent("LookAt snapshot Aim is outside its copied AV closure")
			}
		}
	}
}

func (p *InlinePlayback) clonePhysicalLookAtView(id int32, state *currentLookAtState, m *currentAnimationSnapshot) bool {
	if state == nil || state.physical == nil {
		return false
	}
	original := state.physical
	if original.lookAt == nil || state != &original.lookAt.state {
		if m.issue == nil {
			m.issue = unsupportedCurrent("LookAt playback snapshot lost its actual state alias")
		}
		return true
	}
	copied := m.input(original)
	p.lookAts[id] = &copied.lookAt.state
	return true
}
