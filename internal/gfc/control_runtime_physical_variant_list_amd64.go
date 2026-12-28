// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/native32"
)

type controlRuntimePhysicalVariantListRelease struct {
	memory   *native32.Allocation
	offset   int
	elements *native32.Allocation
	bindings func(*native32.Allocation, int) controlRuntimePhysicalVariantBindings
	free     interface {
		FreeRuntimeNotificationBytes(uint32) error
	}

	entered, completed, freeEntered bool
	result                          error
	begin, end, freeAddress         uint32
	rangeCall                       *controlRuntimePhysicalVariantRangeRelease
}

func (c *controlRuntimePhysicalVariantListRelease) run() (err error) {
	if c == nil {
		return errControlRuntimePhysicalVariant
	}
	if c.entered {
		return c.result
	}
	c.entered = true
	c.result = errors.New("variant list release has no observed completion")
	defer func() {
		if err != nil {
			c.result = err
		} else if c.completed {
			c.result = nil
		}
	}()

	memory, offset, elements, bindings, free := c.memory, c.offset, c.elements, c.bindings, c.free
	c.begin, err = memory.Read32LE(offset + 4)
	if err != nil {
		return err
	}
	if c.begin != 0 {
		c.end, err = memory.Read32LE(offset + 8)
		if err != nil {
			return err
		}
		call := &controlRuntimePhysicalVariantRangeRelease{
			memory: elements, first: c.begin, end: c.end, bindings: bindings,
		}
		c.rangeCall = call
		err = call.run()
		c.rangeCall = call
		if err != nil {
			return err
		}

		c.freeAddress, err = memory.Read32LE(offset + 4)
		if err != nil {
			return err
		}
		if free == nil {
			return errControlRuntimePhysicalVariant
		}
		c.freeEntered = true
		if err = free.FreeRuntimeNotificationBytes(c.freeAddress); err != nil {
			return err
		}
	}

	var zero [4]byte
	if err = memory.WriteAt(offset+4, zero[:]); err != nil {
		return err
	}
	if err = memory.WriteAt(offset+8, zero[:]); err != nil {
		return err
	}
	if err = memory.WriteAt(offset+12, zero[:]); err != nil {
		return err
	}
	c.completed = true
	return nil
}
