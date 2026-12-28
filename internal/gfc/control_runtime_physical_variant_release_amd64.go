// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/native32"
)

var errControlRuntimePhysicalVariant = errors.New("GFC variant release requires its actual cell and reached owner bindings")

type controlRuntimePhysicalVariantRelease struct {
	memory *native32.Allocation
	offset int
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

	entered, completed bool
	result             error
	tag                uint16
	value              uint32
	reference          controlRuntimeNotificationReference
	wideRelease        *controlRuntimeCountedWideRelease
	narrowRelease      *controlRuntimePhysicalNarrowRelease
}

func (c *controlRuntimePhysicalVariantRelease) run() (err error) {
	if c == nil {
		return errControlRuntimePhysicalVariant
	}
	if c.entered {
		return c.result
	}
	c.entered = true
	c.result = errors.New("variant release has no observed completion")
	defer func() {
		if err != nil {
			c.result = err
		} else if c.completed {
			c.result = nil
		}
	}()

	memory, offset := c.memory, c.offset
	c.tag, err = memory.Read16LE(offset)
	if err != nil {
		return err
	}
	switch c.tag {
	case 1:
		c.value, err = memory.Read32LE(offset + 4)
		if err != nil {
			return err
		}
		if c.buffer == nil {
			return errControlRuntimePhysicalVariant
		}

		if err = c.buffer.FreeRuntimePropertyCacheValue(c.value); err != nil {
			return err
		}
	case 2:
		if c.wideCell == nil || c.wideCell.memory != memory || c.wideCell.offset != offset+4 {
			return errControlRuntimePhysicalVariant
		}
		c.wideRelease = &controlRuntimeCountedWideRelease{pool: c.widePool, slot: c.wideCell}
		if err = c.wideRelease.Run(); err != nil {
			return err
		}
	case 3:
		c.narrowRelease = &controlRuntimePhysicalNarrowRelease{
			memory: memory, offset: offset + 4, emptyName: c.narrowEmpty,
			backing: c.narrowBacking, free: c.narrowFree,
		}
		if err = c.narrowRelease.run(); err != nil {
			return err
		}
	case 4, 9:
		c.value, err = memory.Read32LE(offset + 4)
		if err != nil {
			return err
		}
		if c.value != 0 {
			if c.references == nil {
				return errControlRuntimePhysicalVariant
			}
			c.reference, err = c.references.RuntimeNotificationReference(c.value)
			if err != nil {
				return err
			}
			if c.reference == nil {
				return errControlRuntimePhysicalVariant
			}
			if err = c.reference.ReleaseCallbackLinkZero(); err != nil {
				return err
			}
		}
	}

	if err = memory.WriteAt(offset, []byte{0, 0}); err != nil {
		return err
	}
	if err = memory.WriteAt(offset+3, []byte{0}); err != nil {
		return err
	}
	c.completed = true
	return nil
}
