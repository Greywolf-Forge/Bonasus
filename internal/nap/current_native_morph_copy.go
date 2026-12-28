// SPDX-License-Identifier: MIT
package nap

func copyNativeMorph(source, c *currentTimeController, receiver currentNativeControllerReceiver) error {
	old, m := source.morph, c.morph
	if m == nil || m.physical != c {
		return unsupportedCurrent("native Morph Copy lost its typed constructor")
	}
	m.clock, m.dataRef = c.clock, old.dataRef
	m.state.flags = old.state.flags
	if old.state.data != nil {
		if err := m.setPhysicalData(old.state.data, c.target != nil); err != nil {
			return err
		}
	}
	for slot, input := range old.ownedInputs {
		var copied CurrentInterpolatorReference
		switch {
		case input == (CurrentInterpolatorReference{}):
		case input.scalar != nil:
			extra, ok := receiver.(currentNativeScalarControllerReceiver)
			if !ok {
				return unsupportedCurrent("native Morph lacks its common input GetClone receiver")
			}
			value, err := extra.controllerScalar(input.scalar, false)
			if err != nil {
				return err
			}
			if err = value.prepare(); err != nil {
				return err
			}
			copied.scalar = value
		case input.blend != nil:
			extra, ok := receiver.(currentNativeSingleBlendReceiver)
			if !ok {
				return unsupportedCurrent("native Morph Blend lacks its common GetClone receiver")
			}
			value, err := extra.controllerBlend(input.blend)
			if err != nil {
				return err
			}
			copied.blend = value
		default:
			return unsupportedCurrent("native Morph input %d has no Float receiver", slot)
		}
		if err := m.setPhysicalInput(uint16(slot), copied); err != nil {
			return err
		}
	}
	m.linked = true
	return nil
}

func (p *InlinePlayback) aliasNativeMorph(c *currentTimeController) {
	for j := range p.source.channels {
		if p.source.channels[j].physicalController != c {
			continue
		}
		if p.morphs == nil {
			p.morphs = make(map[int32]*currentInlineMorph)
		}
		c.morph.channel = j
		p.morphs[int32(c.record)] = c.morph
		if ref := c.morph.dataRef; ref >= 0 && c.morph.state.data != nil {
			if p.morphData == nil {
				p.morphData = make(map[int32]*currentMorphData)
			}
			p.morphData[ref] = c.morph.state.data
		}
		return
	}
}
