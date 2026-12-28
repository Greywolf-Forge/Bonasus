// SPDX-License-Identifier: MIT
package nap

import "fmt"

type currentNativeMultiReceiver interface {
	copyEmbeddedBlend(source, fresh *currentBlend) error
}

func (c *nativeInlineCopy) copyEmbeddedBlend(source, fresh *currentBlend) error {
	if source == nil || source.life == nil || source.life.snapshot || source.life.terminal ||
		fresh == nil || fresh.life == nil || fresh.life.references != 1 {
		return unsupportedCurrent("native Multi Blend copy lacks its live inline source/constructor")
	}
	return c.copyPhysicalBlendMembers(source, fresh)
}

func (c *nativeInlineCopy) copyPhysicalBlendMembers(source, fresh *currentBlend) error {
	c.blendCopies[source] = fresh
	fresh.flags = source.flags
	fresh.slots = make([]currentBlendSlot, len(source.slots))
	for j := range fresh.slots {
		fresh.slots[j].time = currentBlendUnset
	}
	fresh.threshold = source.threshold
	if source.flags&1 != 0 {
		return nil
	}
	for j, old := range source.slots {
		if old.track != nil {
			return unsupportedCurrent("native unmanaged Multi Blend input CreateClone lacks its physical KF owner")
		}
		fresh.slots[j] = old
	}
	fresh.count, fresh.single = source.count, source.single
	fresh.singleTime, fresh.high, fresh.next = source.singleTime, source.high, source.next
	return nil
}

func (c *nativeInlineCopy) processMultiTarget(source *currentTimeController) error {
	fresh := c.controllerCopies[source]
	if fresh == nil || fresh.multi == nil || source.multi == nil {
		return unsupportedCurrent("native Multi Process lacks its registered controller")
	}
	for j := 0; j < int(source.multi.count); j++ {
		old := source.multi.blends[j]
		if err := c.processPhysicalBlend(old); err != nil {
			return err
		}
		if target := source.multi.targets[j]; target != nil {
			mapped, err := c.controllerTarget(target)
			if err != nil {
				return fmt.Errorf("MultiTarget controller record=%d type=%q slot=%d: %w", source.record, source.life.kind, j, err)
			}
			if mapped != nil {
				fresh.multi.targets[j] = mapped
			}
		}
	}
	return nil
}
