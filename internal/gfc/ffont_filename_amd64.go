// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/native32"
)

type ffontFilenameMemory interface {
	ReadAt(int, []byte) error
	WriteAt(int, []byte) error
	Release() error
}

func newFFontFilenameMemory(size int) (ffontFilenameMemory, error) {
	memory, err := native32.NewAllocation(size)
	if memory == nil {
		return nil, err
	}
	return memory, err
}

type ffontFilenameCopy struct {
	destination *ffontFilenameMemory
	input       string
	allocate    func(int) (ffontFilenameMemory, error)

	memory   ffontFilenameMemory
	copied   int
	entered  bool
	returned bool
	stopped  error
}

func (c *ffontFilenameCopy) stop(stage string, err error) error {
	c.stopped = fmt.Errorf("FFont filename %s: %w", stage, err)
	return c.stopped
}

func (c *ffontFilenameCopy) Run() error {
	if c == nil {
		return errors.New("FFont filename has no copy invocation")
	}
	if c.entered {
		if c.returned {
			return nil
		}
		if c.stopped != nil {
			return c.stopped
		}
		return errors.New("FFont filename copy is already active")
	}
	c.entered = true
	if c.destination == nil || c.allocate == nil {
		return c.stop("binding", errors.New("missing actual member or allocator"))
	}

	basename := ffontSourceBasename(ffontCString(c.input))
	if uint64(len(basename))+1 > math.MaxUint32 {
		return c.stop("allocation extent", errors.New("strlen+1 leaves the x86 DWORD allocation domain"))
	}
	var err error
	c.memory, err = c.allocate(len(basename) + 1)
	if err != nil {
		return c.stop("allocation", err)
	}
	*c.destination = c.memory
	if c.memory == nil {
		return c.stop("byte copy", errors.New("actual NULL destination"))
	}
	for i := 0; i <= len(basename); i++ {
		value := byte(0)
		if i < len(basename) {
			value = basename[i]
		}

		if err := c.memory.WriteAt(i, []byte{value}); err != nil {
			return c.stop("byte copy", err)
		}
		c.copied++
	}
	c.returned = true
	return nil
}

func readFFontFilename(memory ffontFilenameMemory) (string, error) {
	if memory == nil {
		return "", errors.New("FFont reached an actual NULL filename")
	}
	var value []byte
	for offset := 0; ; offset++ {
		var b [1]byte
		if err := memory.ReadAt(offset, b[:]); err != nil {
			return "", err
		}
		if b[0] == 0 {
			return string(value), nil
		}
		value = append(value, b[0])
	}
}

type ffontFilenameRelease struct {
	memory   ffontFilenameMemory
	captured bool
	returned bool
}

func (c *ffontFilenameRelease) Run(destination *ffontFilenameMemory) error {
	if c == nil || destination == nil {
		return errors.New("FFont filename terminal has no actual member")
	}
	if c.returned {
		return nil
	}
	if !c.captured {
		c.memory = *destination
		c.captured = true
	}
	if c.memory != nil {
		if err := c.memory.Release(); err != nil {
			return err
		}
		*destination = nil
	}
	c.returned = true
	return nil
}
