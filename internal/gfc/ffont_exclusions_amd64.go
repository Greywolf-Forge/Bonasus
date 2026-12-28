// SPDX-License-Identifier: MIT
package gfc

import (
	"encoding/binary"
	"errors"

	"bonasusx5/internal/fstring"
)

type ffontExclusionAppend struct {
	font                 *FFont
	unit                 uint16
	oldLength            uint32
	initial, destination fstring.WideData
	storage              *fstring.WideStorageCall
	entered, finished    bool
	err                  error
}

func (f *FFont) appendExclusion(unit uint16) *ffontExclusionAppend {
	return &ffontExclusionAppend{font: f, unit: unit}
}

func (c *ffontExclusionAppend) Run() error {
	if c == nil {
		return fstring.ErrNull
	}
	if c.entered {
		if !c.finished {
			return fstring.ErrActiveCall
		}
		return c.err
	}
	c.entered = true
	c.err = c.run()
	c.finished = true
	return c.err
}

func (c *ffontExclusionAppend) run() error {
	f := c.font
	if f == nil || f.closing || f.closed {
		return errors.New("FFont exclusion append has no live resource")
	}
	c.initial = f.exclusions.Data
	current := c.initial
	length, err := current.Length()
	if err != nil {
		return err
	}
	c.oldLength = length
	if c.unit == 0 || int32(length) < 0 {
		return nil
	}
	length++
	if int32(length) > int32(c.oldLength) {

		capacity, err := current.Capacity()
		if err != nil {
			return err
		}
		if int32(length) > int32(capacity) {
			owner, err := f.process.requireWideStrings()
			if err != nil {
				return err
			}
			reserve := int32(((length*2+33)>>1)&0x7ffffff0) - 1
			c.storage = owner.Storage(&f.exclusions, reserve)
			if err := c.storage.Run(); err != nil {
				return err
			}
		}
		var header [4]byte
		binary.LittleEndian.PutUint32(header[:], length)
		if err := f.exclusions.Data.WriteAt(-4, header[:]); err != nil {
			return err
		}
		current = f.exclusions.Data
		actualLength, err := current.Length()
		if err != nil {
			return err
		}
		c.destination = current
		if err := c.destination.WriteAt(int(actualLength)*2, []byte{0, 0}); err != nil {
			return err
		}
	}

	c.destination = f.exclusions.Data
	var word [2]byte
	binary.LittleEndian.PutUint16(word[:], c.unit)
	return c.destination.WriteAt(int(c.oldLength)*2, word[:])
}

func (f *FFont) excludes(unit uint16) (bool, error) {
	if f == nil {
		return false, fstring.ErrNull
	}
	data := f.exclusions.Data
	length, err := data.Length()
	if err != nil {
		return false, err
	}
	if int32(length) <= 0 {
		return false, nil
	}
	for offset := 0; ; offset += 2 {
		var word [2]byte
		if err := data.ReadAt(offset, word[:]); err != nil {
			return false, err
		}
		value := binary.LittleEndian.Uint16(word[:])
		if value == unit {

			found, err := data.Advance(int32(offset / 2)).Address32()
			if err != nil {
				return false, err
			}
			current, err := f.exclusions.Data.Address32()
			if err != nil {
				return false, err
			}
			return int32(found-current)>>1 != -1, nil
		}
		if value == 0 {
			return false, nil
		}
	}
}

func (f *FFont) closeExclusions() error {
	owner, err := f.process.requireWideStrings()
	if err != nil {
		return err
	}
	if f.exclusionsClose == nil {
		f.exclusionsClose = owner.Release(f.exclusions.Data)
	}
	if err := f.exclusionsClose.Run(); err != nil {
		return err
	}
	empty, err := owner.NewSlot()
	if err != nil {
		return err
	}
	f.exclusions.Data = empty.Data
	return nil
}
