// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/nap"
)

type minimapPixelBirthCall struct {
	child *minimapCameraState

	entered, completed bool
	result             error
	pixels             *nap.CurrentPixelData
	width, height      uint32
}

func minimapPixelDimensionMask(axis uint32) uint32 {
	v := axis + axis - 1
	v |= v >> 1
	v |= v >> 2
	v |= v >> 4
	v |= v >> 8
	v |= v >> 16
	return v
}

func (c *minimapPixelBirthCall) run() (err error) {
	if c == nil {
		return errors.New("minimap pixel birth lacks its retained invocation")
	}
	if c.entered {
		return c.result
	}
	c.entered = true
	c.result = errors.New("minimap pixel birth has no observed completion")
	defer func() {
		if err != nil {
			c.result = err
		} else if c.completed {
			c.result = nil
		}
	}()

	child := c.child
	pixels := nap.AllocateCurrentPixelData()
	c.pixels = pixels

	if child == nil || !child.initialWordsKnown {
		return errors.New("minimap pixel birth reached unknown child axes")
	}
	heightMask := minimapPixelDimensionMask(child.axis4)
	widthMask := minimapPixelDimensionMask(child.axis0)
	c.height = heightMask + 1
	c.width = widthMask + 1

	err = pixels.Construct(c.width, c.height, nap.CurrentPixelBGRA32)
	c.pixels = pixels
	if err != nil {
		return err
	}
	c.completed = true
	return nil
}
