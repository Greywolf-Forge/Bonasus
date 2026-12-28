// SPDX-License-Identifier: MIT
package fstring

import (
	"encoding/binary"
	"errors"
	"fmt"
)

var (
	ErrMultibyteStateUnbound    = errors.New("FString current CRT conversion state is not bound")
	ErrMultibyteModeUnsupported = errors.New("FString current CRT multibyte mode is not implemented")
)

type MultibyteConversionState interface {
	ReadMultibyteMode() (uint32, error)
}

type BorrowMultibyteConversionState func() (MultibyteConversionState, error)

type MultibyteToWideCall struct {
	state       callState
	borrow      BorrowMultibyteConversionState
	current     MultibyteConversionState
	destination WideData
	source      Allocation
	sourceAt    int
	limit       uint32
	count       uint32
	result      uint32
}

func NewMultibyteToWideCall(destination WideData, source Allocation, byteOffset int, limit uint32, borrow BorrowMultibyteConversionState) *MultibyteToWideCall {
	return &MultibyteToWideCall{
		borrow: borrow, destination: destination, source: source,
		sourceAt: byteOffset, limit: limit,
	}
}

func (c *MultibyteToWideCall) Run() (uint32, error) {
	if c == nil {
		return 0, ErrNull
	}
	err := runWide(&c.state, c.run)
	return c.result, err
}

func (c *MultibyteToWideCall) run() error {
	if c.borrow == nil {
		return ErrMultibyteStateUnbound
	}
	var err error
	c.current, err = c.borrow()
	if err != nil {
		return err
	}
	if !c.destination.IsNull() && c.limit == 0 {
		return nil
	}
	if c.current == nil {
		return ErrMultibyteStateUnbound
	}
	mode, err := c.current.ReadMultibyteMode()
	if err != nil {
		return err
	}
	if mode != 0 {
		return fmt.Errorf("%w: %#x", ErrMultibyteModeUnsupported, mode)
	}
	if c.destination.IsNull() {
		c.result, err = multibyteCRTLength(c.source, c.sourceAt)
		return err
	}
	for c.count < c.limit {
		at := c.sourceAt + int(c.count)
		value, err := multibyteByte(c.source, at)
		if err != nil {
			return err
		}
		word := [2]byte{value, 0}
		if err := c.destination.WriteAt(int(c.count)*2, word[:]); err != nil {
			return err
		}

		value, err = multibyteByte(c.source, at)
		if err != nil {
			return err
		}
		if value == 0 {
			c.result = c.count
			return nil
		}
		c.count++
	}
	c.result = c.count
	return nil
}

func multibyteByte(source Allocation, at int) (byte, error) {
	if source == nil {
		return 0, ErrNull
	}
	var value [1]byte
	if err := source.ReadAt(at, value[:]); err != nil {
		return 0, err
	}
	return value[0], nil
}

func multibyteCRTLength(source Allocation, at int) (uint32, error) {
	if source == nil {
		return 0, ErrNull
	}
	address, err := source.Address32(at)
	if err != nil {
		return 0, err
	}
	var count uint32
	for (address+count)&3 != 0 {
		value, err := multibyteByte(source, at+int(count))
		if err != nil {
			return 0, err
		}
		if value == 0 {
			return count, nil
		}
		count++
	}
	for {
		var bytes [4]byte
		if err := source.ReadAt(at+int(count), bytes[:]); err != nil {
			return 0, err
		}
		word := binary.LittleEndian.Uint32(bytes[:])
		candidate := ((word + 0x7efefeff) ^ ^word) & 0x81010100
		count += 4
		if candidate == 0 {
			continue
		}
		if err := source.ReadAt(at+int(count-4), bytes[:]); err != nil {
			return 0, err
		}
		for i, value := range bytes {
			if value == 0 {
				return count - 4 + uint32(i), nil
			}
		}
	}
}
