// SPDX-License-Identifier: MIT
package nap

func (c *nativeInlineCopy) controllerBlend(source *currentBlend) (*currentBlend, error) {
	if source == nil {
		return nil, nil
	}
	if source.life == nil || source.life.terminal || source.life.snapshot {
		return nil, unsupportedCurrent("native Single Blend lacks its live physical source")
	}
	if old := c.blendCopies[source]; old != nil {
		return old, nil
	}
	return c.directControllerBlend(source)
}

func (c *nativeInlineCopy) directControllerBlend(source *currentBlend) (*currentBlend, error) {
	if source == nil {
		return nil, nil
	}
	if source.life == nil || source.life.terminal || source.life.snapshot {
		return nil, unsupportedCurrent("native typed Blend lacks its live physical source")
	}
	if source.life.kind != "NiBlendBoolInterpolator" && source.life.kind != "NiBlendFloatInterpolator" && source.life.kind != "NiBlendPoint3Interpolator" {
		return nil, unsupportedCurrent("native Single Blend %s lacks its typed Copy", source.life.kind)
	}
	fresh := newCurrentBlendBase(0, 0)
	fresh.slots = nil
	fresh.life = &currentAnimationLifetime{kind: source.life.kind}
	if err := c.copyPhysicalBlendMembers(source, fresh); err != nil {
		return fresh, err
	}
	fresh.floatValue, fresh.boolValue = source.floatValue, source.boolValue
	if source.life.kind == "NiBlendPoint3Interpolator" {
		fresh.pointValue, fresh.pointHas = source.pointValue, source.pointHas
	}
	return fresh, nil
}

func (c *nativeInlineCopy) processPhysicalBlend(source *currentBlend) error {
	if source == nil || source.life == nil || source.life.terminal || source.life.snapshot {
		return unsupportedCurrent("native Blend Process lacks its live physical source")
	}
	c.processed[source] = true
	fresh := c.blendCopies[source]
	if fresh == nil {
		return unsupportedCurrent("native Blend Process lacks its registered copy")
	}
	for _, slot := range source.slots {
		input := slot.physicalInput.value.root()
		if input.isNull() {
			if slot.track != nil {
				return unsupportedCurrent("native Blend Process lacks its physical slot input")
			}
			continue
		}
		switch {
		case input.interpolator != nil && input == (currentSourceRootReference{interpolator: input.interpolator}):
			if err := c.processTransformInput(input.interpolator); err != nil {
				return err
			}
		case input.scalar != nil && input == (currentSourceRootReference{scalar: input.scalar}):
			c.processed[input.scalar] = true
		case input.point3 != nil && input == (currentSourceRootReference{point3: input.point3}):
			c.processed[input.point3] = true
		default:
			return unsupportedCurrent("native Blend slot Process lacks its actual typed receiver")
		}
	}
	if source.cached != nil {
		fresh.cached = c.transformCopies[source.cached]
		if fresh.cached == nil {
			fresh.cached = source.cached
		}
	}
	if source.cachedScalar != nil {
		fresh.cachedScalar = c.scalarCopies[source.cachedScalar]
		if fresh.cachedScalar == nil {
			fresh.cachedScalar = source.cachedScalar
		}
	}
	if source.cachedPoint3 != nil {
		fresh.cachedPoint3 = c.point3Copies[source.cachedPoint3]
		if fresh.cachedPoint3 == nil {
			fresh.cachedPoint3 = source.cachedPoint3
		}
	}
	return nil
}
