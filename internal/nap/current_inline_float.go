// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"math"
)

func (p *InlinePlayback) addCurrentFloat(source *currentFloatSource) {
	if source == nil {
		return
	}
	if p.floats == nil {
		p.floats = make(map[int32]*currentFloatState)
	}
	if p.floats[source.record] == nil {
		p.floats[source.record] = &currentFloatState{source: source, value: source.value, last: -math.MaxFloat32}
	}
}

func (p *InlinePlayback) prepareCurrentFloats() {
	p.floats = make(map[int32]*currentFloatState)
	for _, channel := range p.source.channels {
		p.addCurrentFloat(channel.floatInput)
	}
}

func (p *InlinePlayback) sampleCurrentFloat(source *currentFloatSource, at float32) (float32, bool, error) {
	if source == nil {
		return 0, false, nil
	}
	state := p.floats[source.record]
	if state == nil {
		return 0, false, fmt.Errorf("missing physical CURRENT Float #%d", source.record)
	}
	return state.sample(at)
}

func (p *InlinePlayback) cloneCurrentFloats(source *InlinePlayback) {
	p.floats = make(map[int32]*currentFloatState, len(source.floats))
	for id, state := range source.floats {
		copy := *state
		copy.compact = state.compact.snapshot(nil)
		p.floats[id] = &copy
	}
}
