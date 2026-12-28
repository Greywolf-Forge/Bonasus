// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/nap"
)

type minimapProcessPixelZeroCall struct {
	process *ffontProcess
	index   int

	pixels        *nap.CurrentPixelData
	entered       bool
	completed     bool
	result        error
	count         uint32
	cursor        uint32
	wordRemaining uint32
	byteRemaining uint32
}

func (c *minimapProcessPixelZeroCall) run() error {
	if c == nil {
		return errors.New("minimap pixel zero has no call frame")
	}
	if c.entered {
		return c.result
	}
	c.entered = true
	c.result = errors.New("minimap pixel zero did not return")
	finish := func(err error) error {
		c.result = err
		c.completed = err == nil
		return err
	}
	if c.process == nil || c.process.issuer == nil || c.index < 0 || c.index >= 4 {
		return finish(errors.New("minimap pixel zero has no actual process slot"))
	}

	pixels := c.process.minimapPixels[c.index]
	c.pixels = pixels
	end, err := pixels.ReadMipOffset(1)
	if err != nil {
		return finish(err)
	}
	startForCount, err := pixels.ReadMipOffset(0)
	if err != nil {
		return finish(err)
	}
	c.count = end - startForCount

	cursor, err := pixels.ReadMipOffset(0)
	if err != nil {
		return finish(err)
	}
	c.cursor = cursor
	c.wordRemaining = c.count >> 2
	c.byteRemaining = c.count & 3
	var zero [4]byte
	for c.wordRemaining != 0 {

		if err := pixels.WritePixelBytes(c.cursor, zero[:]); err != nil {
			return finish(err)
		}
		c.cursor += 4
		c.wordRemaining--
	}
	for c.byteRemaining != 0 {
		if err := pixels.WritePixelBytes(c.cursor, zero[:1]); err != nil {
			return finish(err)
		}
		c.cursor++
		c.byteRemaining--
	}

	return finish(nil)
}
