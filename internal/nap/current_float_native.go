// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"math"
)

func (p *InlinePlayback) cloneNativeFloats(source *InlinePlayback, lights map[int32]*currentLightController) error {
	p.floats = make(map[int32]*currentFloatState)
	retain := func(input *currentFloatSource) error {
		if input == nil || p.floats[input.record] != nil {
			return nil
		}
		state := source.floats[input.record]
		if state == nil || state.source == nil {
			return fmt.Errorf("native CURRENT clone lacks its physical Float state #%d", input.record)
		}
		copy := *state
		copy.last = -math.MaxFloat32
		p.floats[input.record] = &copy
		return nil
	}
	for _, channel := range p.source.channels {
		if err := retain(channel.floatInput); err != nil {
			return err
		}
	}
	for _, control := range lights {
		if err := retain(control.channel.floatInput); err != nil {
			return err
		}
	}
	return nil
}
