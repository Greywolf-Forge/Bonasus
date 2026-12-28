// SPDX-License-Identifier: MIT
package nap

import "errors"

func isCurrentPhysicalNamedController(kind string) bool {
	return kind == "NiPSysEmitterCtlr" || isCurrentPhysicalEmitterFloatController(kind) || kind == "NiPSysModifierActiveCtlr"
}

func (p *InlinePlayback) aliasPhysicalModifierActive(c *currentTimeController, replace bool) error {
	if p == nil || c == nil || c.life.kind != "NiPSysModifierActiveCtlr" {
		return errors.New("physical ModifierActive alias lacks its existing owner")
	}
	if input := c.scalar; input != nil {
		if input.boolean == nil {
			return unsupportedCurrent("physical ModifierActive lacks its typed Bool input")
		}
		id := int32(input.record)
		if old := p.bools[id]; old != nil && old != input.boolean && !replace {
			return unsupportedCurrent("native Bool #%d names distinct physical inputs", id)
		}
		if p.bools == nil {
			p.bools = make(map[int32]*currentBoolState)
		}
		p.bools[id] = input.boolean
	}
	id := int32(c.record)
	if old := p.namedModifiers[id]; old != nil && old != &c.named && !replace {
		return unsupportedCurrent("native named controller #%d names distinct physical allocations", id)
	}
	if p.namedModifiers == nil {
		p.namedModifiers = make(map[int32]*currentNamedModifier)
	}
	p.namedModifiers[id] = &c.named
	return nil
}
