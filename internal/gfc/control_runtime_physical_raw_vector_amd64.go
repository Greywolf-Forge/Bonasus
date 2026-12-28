// SPDX-License-Identifier: MIT
package gfc

import "errors"

type controlRuntimePhysicalRawVectorRelease struct {
	words controlRuntimeConstructorWords
	free  interface{ FreeRuntimeNotificationBytes(uint32) error }

	entered, completed, freeEntered bool
	result                          error
	begin                           uint32
}

func (c *controlRuntimePhysicalRawVectorRelease) run() (err error) {
	if c == nil {
		return errControlRuntimeConstructorWords
	}
	if c.entered {
		return c.result
	}
	c.entered = true
	c.result = errors.New("physical raw vector release has no observed completion")
	defer func() {
		if err != nil {
			c.result = err
		} else if c.completed {
			c.result = nil
		}
	}()

	words, free := c.words, c.free
	if words == nil {
		return errControlRuntimeConstructorWords
	}
	c.begin, err = words.ReadConstructorWord(4)
	if err != nil {
		return err
	}
	if c.begin != 0 {
		if free == nil {
			return errControlRuntimeNotification
		}
		c.freeEntered = true
		if err = free.FreeRuntimeNotificationBytes(c.begin); err != nil {
			return err
		}
	}
	if err = clearControlRuntimeVectorFooter(words); err != nil {
		return err
	}
	c.completed = true
	return nil
}
