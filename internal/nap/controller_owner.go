// SPDX-License-Identifier: MIT
package nap

import "errors"

func (p *InlinePlayback) SampleController(id int32, owner int, current *PoseNode, at float32, cache *InlineTimeCache) (bool, error) {
	if p == nil {
		return false, nil
	}
	for index, ch := range p.source.channels {
		if ch.controller != id {
			continue
		}
		if ch.node != owner && int(ch.property) != owner {
			return true, errors.New("inline controller belongs to another owner")
		}

		if cache == nil && !(ch.clock.Flags&0x20 != 0 && (ch.visibility || ch.textureInput != nil || ch.modifierActive != nil)) {
			return true, errors.New("missing inline controller clock cache")
		}
		if ch.node >= 0 && ch.modifierActive == nil {
			if current == nil {
				return true, errors.New("inline AV controller lacks CURRENT words")
			}
			p.nodes[owner] = *current
		}
		if err := p.sampleChannel(index, at, cache); err != nil {
			return true, err
		}
		if ch.node >= 0 && ch.modifierActive == nil {
			*current = p.nodes[owner]
		}
		return true, nil
	}
	return false, nil
}

func (p *InlinePlayback) HandlesController(id int32) bool {
	if p == nil {
		return false
	}
	for _, c := range p.source.channels {
		if c.controller == id {
			return true
		}
	}
	return false
}
func (p *EmissionPlan) HandlesController(id int32) bool {
	if p == nil {
		return false
	}
	for _, op := range p.ops {
		if op.record == id {
			return true
		}
	}
	return false
}
