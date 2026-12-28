// SPDX-License-Identifier: MIT
package gfc

import "errors"

type controlRuntimeCountedTextProviderRetirement struct {
	words  controlRuntimeConstructorWords
	cell   *controlRuntimeCountedWideCell
	pool   *controlRuntimeCountedWidePool
	borrow func(uint32) controlRuntimePhysicalMemberBinding
	free   interface{ FreeRuntimeNotificationBytes(uint32) error }

	entered, completed bool
	result             error
	link               uint32
	member             *controlRuntimePhysicalMemberRetirement
	release            *controlRuntimeCountedWideRelease
	vector             *controlRuntimePhysicalRawVectorRelease
	base               *controlRuntimeCursorNullBase
}

func (birth *controlRuntimeCountedTextProviderBirth) retirement(
	borrow func(uint32) controlRuntimePhysicalMemberBinding,
	free interface{ FreeRuntimeNotificationBytes(uint32) error },
) *controlRuntimeCountedTextProviderRetirement {
	c := &controlRuntimeCountedTextProviderRetirement{borrow: borrow, free: free}
	if birth != nil {
		c.words = controlRuntimeCursorWords{memory: birth.memory}
		c.cell = &birth.value
		c.pool = birth.pool
	}
	return c
}

func (c *controlRuntimeCountedTextProviderRetirement) run() (err error) {
	if c == nil {
		return errControlCountedWide
	}
	if c.entered {
		return c.result
	}
	c.entered = true
	c.result = errors.New("counted provider retirement has no observed completion")
	defer func() {
		if err != nil {
			c.result = err
		} else if c.completed {
			c.result = nil
		}
	}()
	words, cell, pool, borrow, free := c.words, c.cell, c.pool, c.borrow, c.free
	if words == nil {
		return errControlRuntimeConstructorWords
	}
	member := &controlRuntimePhysicalMemberRetirement{
		words: controlRuntimeConstructorSubobject{whole: words, offset: 0x38},
		pool:  pool, borrow: borrow, free: free,
	}
	c.member = member
	err = member.run()
	c.member = member
	if err != nil {
		return err
	}

	release := &controlRuntimeCountedWideRelease{pool: pool, slot: cell}
	c.release = release
	err = release.Run()
	c.release = release
	if err != nil {
		return err
	}

	vector := &controlRuntimePhysicalRawVectorRelease{
		words: controlRuntimeConstructorSubobject{whole: words, offset: 0x20},
		free:  free,
	}
	c.vector = vector
	err = vector.run()
	c.vector = vector
	if err != nil {
		return err
	}

	for _, off := range [...]uint32{0x1c, 0x18, 0x14} {
		if err = words.StoreConstructorWord(off, 0xae4d40); err != nil {
			return err
		}
	}

	c.link, err = words.ReadConstructorWord(0x10)
	if err != nil {
		return err
	}
	if c.link != 0 {
		return errControlRuntimeCallbackState
	}
	base := &controlRuntimeCursorNullBase{words: words}
	c.base = base
	err = disposeControlRuntimeCallbackState(base)
	c.base = base
	if err != nil {
		return err
	}
	if base.err != nil {
		return base.err
	}
	c.completed = true
	return nil
}
