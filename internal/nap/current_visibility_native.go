// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

func (p *InlinePlayback) cloneNativeBools(source *InlinePlayback) error {
	p.bools = make(map[int32]*currentBoolState)
	for _, channel := range p.source.channels {
		input := channel.boolInput
		if input == nil || p.bools[input.record] != nil {
			continue
		}
		if input.timeline {
			return unsupportedCurrent("native CURRENT BoolTimeline copy requires its typed history constructor/copy suffix")
		}
		state := source.bools[input.record]
		if state == nil {
			return errors.New("native CURRENT clone lacks its physical Bool state")
		}
		copy := *state
		copy.last = -math.MaxFloat32
		p.bools[input.record] = &copy
	}
	return nil
}
