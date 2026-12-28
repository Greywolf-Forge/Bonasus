// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/native32"
)

var errControlRuntimePhysicalMember = errors.New("physical member content storage is not bound")

type controlRuntimePhysicalMemberBinding struct {
	memory, elements *native32.Allocation
	variants         func(*native32.Allocation, int) controlRuntimePhysicalVariantBindings
}

type controlRuntimePhysicalMemberContentRelease struct {
	words  controlRuntimeConstructorWords
	borrow func(uint32) controlRuntimePhysicalMemberBinding
	free   interface{ FreeRuntimeNotificationBytes(uint32) error }
	pool   *controlRuntimeCountedWidePool

	entered, completed                        bool
	rawOuterFreeEntered, listOuterFreeEntered bool
	finalFreeEntered                          bool
	result                                    error
	index, displacement, recordBase           uint32
	rawObject, listObject, finalAddress       uint32
	recordMemory, finalMemory                 *native32.Allocation
	rawCall                                   *controlRuntimePhysicalRawVectorRelease
	listCall                                  *controlRuntimePhysicalVariantListRelease
}

func (c *controlRuntimePhysicalMemberContentRelease) run() (err error) {
	if c == nil {
		return errControlRuntimePhysicalMember
	}
	if c.entered {
		return c.result
	}
	c.entered = true
	c.result = errors.New("physical member content release has no observed completion")
	defer func() {
		if err != nil {
			c.result = err
		} else if c.completed {
			c.result = nil
		}
	}()

	words, borrow, free, pool := c.words, c.borrow, c.free, c.pool
	if words == nil {
		return errControlRuntimeConstructorWords
	}
	capacity, err := words.ReadConstructorWord(0x18)
	if err != nil {
		return err
	}
	if capacity == 0 {
		c.completed = true
		return nil
	}
	var index, displacement uint32
	count, err := words.ReadConstructorWord(0x1c)
	if err != nil {
		return err
	}
	view := func(address uint32) controlRuntimePhysicalMemberBinding {
		if borrow == nil {
			return controlRuntimePhysicalMemberBinding{}
		}
		return borrow(address)
	}
	readSlot := func(field uint32) (uint32, error) {
		base, err := words.ReadConstructorWord(0x20)
		if err != nil {
			return 0, err
		}
		memory := view(base).memory
		c.recordBase, c.recordMemory = base, memory
		actualBase, err := memory.Address32(0)
		if err != nil {
			return 0, err
		}
		address := base + displacement + field
		offset := int(int64(address) - int64(actualBase))
		return memory.Read32LE(offset)
	}
	objectView := func(address uint32) (controlRuntimePhysicalMemberBinding, error) {
		b := view(address)
		actual, err := b.memory.Address32(0)
		if err != nil {
			return b, err
		}
		if actual != address {
			return b, errControlRuntimePhysicalMember
		}
		return b, nil
	}

	for index < count {
		c.index, c.displacement = index, displacement
		c.rawOuterFreeEntered, c.listOuterFreeEntered = false, false
		c.rawCall, c.listCall = nil, nil
		raw, err := readSlot(4)
		if err != nil {
			return err
		}
		c.rawObject = raw
		if raw != 0 {
			b, err := objectView(raw)
			if err != nil {
				return err
			}
			call := &controlRuntimePhysicalRawVectorRelease{
				words: controlRuntimeCursorWords{memory: b.memory}, free: free,
			}
			c.rawCall = call
			err = call.run()
			c.rawObject, c.rawCall = raw, call
			if err != nil {
				return err
			}
			if free == nil {
				return errControlRuntimePhysicalMember
			}
			c.rawOuterFreeEntered = true
			if err = free.FreeRuntimeNotificationBytes(raw); err != nil {
				return err
			}
		}

		list, err := readSlot(8)
		if err != nil {
			return err
		}
		c.listObject = list
		if list != 0 {
			b, err := objectView(list)
			if err != nil {
				return err
			}
			call := &controlRuntimePhysicalVariantListRelease{
				memory: b.memory, elements: b.elements, bindings: b.variants, free: free,
			}
			c.listCall = call
			err = call.run()
			c.listObject, c.listCall = list, call
			if err != nil {
				return err
			}
			if free == nil {
				return errControlRuntimePhysicalMember
			}
			c.listOuterFreeEntered = true
			if err = free.FreeRuntimeNotificationBytes(list); err != nil {
				return err
			}
		}
		index++
		displacement += 12
		c.index, c.displacement = index, displacement
		count, err = words.ReadConstructorWord(0x1c)
		if err != nil {
			return err
		}
	}

	c.finalAddress, err = words.ReadConstructorWord(0x20)
	if err != nil {
		return err
	}
	var owner *native32.Allocation
	if c.finalAddress != 0 {
		b, err := objectView(c.finalAddress)
		if err != nil {
			return err
		}
		owner = b.memory
	}
	c.finalMemory = owner
	if pool == nil || pool.free == nil {
		return errControlCountedWide
	}
	c.finalFreeEntered = true
	err = pool.free(owner)
	c.finalMemory = owner
	if err != nil {
		return err
	}
	for _, offset := range [...]uint32{0x20, 0x1c, 0x18} {
		if err = words.StoreConstructorWord(offset, 0); err != nil {
			return err
		}
	}
	c.completed = true
	return nil
}
