// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"math"
)

func (p *InlinePlayback) cloneNativePoints(source *InlinePlayback, lights map[int32]*currentLightController) error {
	p.points = make(map[int32]*currentPoint3State)
	retain := func(input *currentPoint3Source) error {
		if input == nil || p.points[input.record] != nil {
			return nil
		}
		state := source.points[input.record]
		if state == nil || state.source == nil {
			return fmt.Errorf("native CURRENT clone lacks its physical Point3 state #%d", input.record)
		}
		copy := *state
		copy.last = -math.MaxFloat32
		p.points[input.record] = &copy
		return nil
	}
	for _, channel := range p.source.channels {
		if err := retain(channel.pointInput); err != nil {
			return err
		}
	}
	for _, control := range lights {
		if err := retain(control.channel.pointInput); err != nil {
			return err
		}
	}
	return nil
}
