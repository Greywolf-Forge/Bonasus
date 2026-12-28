// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

func (p *EmissionPlayback) CloneNativeSystemTime(current *float32) (*EmissionPlayback, error) {
	if p == nil {
		return nil, nil
	}
	if p.source == nil || current == nil || current == p.systemTime ||
		len(p.ops) != len(p.source.ops) {
		return nil, errors.New("native emission copy lacks distinct typed System/controller owners")
	}
	if p.first != nil || p.issue != nil || p.actions != nil {
		return nil, unsupportedCurrent("native emission copy reached a suspended controller call")
	}
	out := p.source.instanceWithSystemTime(current)
	for i, op := range p.source.ops {
		if op.clockOnly {
			return nil, unsupportedCurrent("native emission direction controller requires its typed input copy")
		}
		if op.clock.Flags&0x20 != 0 {
			return nil, unsupportedCurrent("native emission managed controller requires its physical input bank")
		}
		out.ops[i].clock = p.ops[i].clock
		out.ops[i].clock.scaled = -math.MaxFloat32
		out.ops[i].clock.key = 0

	}
	if p.emitterFlag != nil {
		active := *p.emitterFlag
		out.emitterFlag = &active
	}
	return out, nil
}
