// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/native32"
)

type controlRuntimeConstructorSubobject struct {
	whole  controlRuntimeConstructorWords
	offset uint32
}

func (w controlRuntimeConstructorSubobject) ReadConstructorWord(offset uint32) (uint32, error) {
	return w.whole.ReadConstructorWord(w.offset + offset)
}
func (w controlRuntimeConstructorSubobject) StoreConstructorWord(offset, bits uint32) error {
	return w.whole.StoreConstructorWord(w.offset+offset, bits)
}

type controlRuntimeCountedTextProviderBirth struct {
	memory    *native32.Allocation
	rawReads  *native32.RawReader
	pool      *controlRuntimeCountedWidePool
	value     controlRuntimeCountedWideCell
	entered   bool
	completed bool
	result    error
}

func (c *controlRuntimeCountedTextProviderBirth) Run() (err error) {
	if c == nil {
		return errors.New("counted text provider constructor has no borrowed frame")
	}
	if c.entered {
		return c.result
	}
	c.entered = true
	c.result = errors.New("counted text provider constructor has no observed completion")
	defer func() {

		if err != nil {
			c.result = err
		} else if c.completed {
			c.result = nil
		}
	}()
	words := controlRuntimeCursorWords{memory: c.memory}
	if err = constructControlRuntimeConstructorBase(words); err != nil {
		return err
	}

	for _, word := range [...][2]uint32{
		{0x18, 0xae5544}, {0x14, 0xae5ebc}, {0x18, 0xae5e3c},
		{0x1c, 0xae55c4}, {0x24, 0}, {0x28, 0}, {0x2c, 0},
		{0x30, 0xbc81f0}, {0, 0xae5d2c}, {4, 0xae5d24},
		{0x14, 0xae5c2c}, {0x18, 0xae5bac}, {0x1c, 0xae5b64},
	} {
		if err = words.StoreConstructorWord(word[0], word[1]); err != nil {
			return err
		}
	}

	if c.pool == nil || c.pool.empty == nil {
		return errControlCountedWide
	}
	c.value.memory, c.value.offset = c.memory, 0x34
	if err = c.value.store(c.pool.empty); err != nil {
		return err
	}

	var memberWords controlRuntimeConstructorWords = words
	if c.rawReads != nil {
		memberWords = controlRuntimeRawConstructorWords{controlRuntimeCursorWords: words, reads: c.rawReads}
	}
	member := controlRuntimeConstructorSubobject{whole: memberWords, offset: 0x38}
	if err = constructControlRuntimeConstructorBase(member); err != nil {
		return err
	}

	for _, word := range [...][2]uint32{
		{0x4c, 0xae5a04}, {0x54, 0}, {0x50, 0}, {0x58, 0},
		{0x38, 0xaae2a0}, {0x3c, 0xaae29c}, {0x4c, 0xaae1b8},
	} {
		if err = words.StoreConstructorWord(word[0], word[1]); err != nil {
			return err
		}
	}
	c.completed = true
	return nil
}
