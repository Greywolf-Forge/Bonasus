// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/native32"
)

type controlRuntimePhysicalVariantBindings struct {
	buffer interface {
		FreeRuntimePropertyCacheValue(uint32) error
	}
	references interface {
		RuntimeNotificationReference(uint32) (controlRuntimeNotificationReference, error)
	}
	widePool      *controlRuntimeCountedWidePool
	wideCell      *controlRuntimeCountedWideCell
	narrowEmpty   *native32.Allocation
	narrowBacking *native32.Allocation
	narrowFree    func(*native32.Allocation) error
}

type controlRuntimePhysicalVariantRangeRelease struct {
	memory     *native32.Allocation
	first, end uint32
	bindings   func(*native32.Allocation, int) controlRuntimePhysicalVariantBindings

	entered, completed bool
	result             error
	current            uint32
	element            *controlRuntimePhysicalVariantRelease
}

func (c *controlRuntimePhysicalVariantRangeRelease) run() (err error) {
	if c == nil {
		return errControlRuntimePhysicalVariant
	}
	if c.entered {
		return c.result
	}
	c.entered = true
	c.result = errors.New("variant range release has no observed completion")
	defer func() {
		if err != nil {
			c.result = err
		} else if c.completed {
			c.result = nil
		}
	}()

	memory, current, end, bindings := c.memory, c.first, c.end, c.bindings
	c.current = current
	if current == end {
		c.completed = true
		return nil
	}
	base, err := memory.Address32(0)
	if err != nil {
		return err
	}

	for current != end {

		offset := int(int64(current) - int64(base))
		var owners controlRuntimePhysicalVariantBindings
		if bindings != nil {
			owners = bindings(memory, offset)
		}
		element := &controlRuntimePhysicalVariantRelease{
			memory: memory, offset: offset,
			buffer: owners.buffer, references: owners.references,
			widePool: owners.widePool, wideCell: owners.wideCell,
			narrowEmpty: owners.narrowEmpty, narrowBacking: owners.narrowBacking,
			narrowFree: owners.narrowFree,
		}
		c.current, c.element = current, element
		err = element.run()

		c.current, c.element = current, element
		if err != nil {
			return err
		}
		current += 12
		c.current = current
	}
	c.completed = true
	return nil
}
