// SPDX-License-Identifier: MIT
package gfc

import "errors"

type controlRuntimePhysicalMemberRetirement struct {
	words  controlRuntimeConstructorWords
	borrow func(uint32) controlRuntimePhysicalMemberBinding
	free   interface{ FreeRuntimeNotificationBytes(uint32) error }
	pool   *controlRuntimeCountedWidePool

	entered, completed bool
	result             error
	link               uint32
	content            *controlRuntimePhysicalMemberContentRelease
	base               *controlRuntimeCursorNullBase
}

func (c *controlRuntimePhysicalMemberRetirement) run() (err error) {
	if c == nil {
		return errControlRuntimePhysicalMember
	}
	if c.entered {
		return c.result
	}
	c.entered = true
	c.result = errors.New("physical member retirement has no observed completion")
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
	for _, p := range [...][2]uint32{{0, 0xaae2a0}, {4, 0xaae29c}, {0x14, 0xaae1b8}} {
		if err = words.StoreConstructorWord(p[0], p[1]); err != nil {
			return err
		}
	}
	content := &controlRuntimePhysicalMemberContentRelease{
		words: words, borrow: borrow, free: free, pool: pool,
	}
	c.content = content
	err = content.run()
	c.content = content
	if err != nil {
		return err
	}
	if err = words.StoreConstructorWord(0x14, 0xae4d40); err != nil {
		return err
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
