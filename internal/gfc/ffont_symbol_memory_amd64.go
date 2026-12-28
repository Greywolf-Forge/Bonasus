// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"fmt"

	"bonasusx5/internal/native32"
)

type ffontSymbolMemory interface {
	Read32LE(int) (uint32, error)
	WriteAt(int, []byte) error
	Release() error
}

func newFFontSymbolMemory(size int) (ffontSymbolMemory, error) {
	memory, err := native32.NewAllocation(size)
	if memory == nil {
		return nil, err
	}
	return memory, err
}

type ffontProviderConstruction struct {
	provider *FFontProvider
	source   FFontSymbolCountSource
	allocate func(int) (ffontSymbolMemory, error)

	memory   ffontSymbolMemory
	entered  bool
	returned bool
	stopped  error
}

func (c *ffontProviderConstruction) stop(stage string, err error) error {
	c.stopped = fmt.Errorf("FFont provider constructor %s: %w", stage, err)
	if c.provider != nil {
		c.provider.constructErr = c.stopped
	}
	return c.stopped
}

func (c *ffontProviderConstruction) Run() error {
	if c == nil {
		return errors.New("FFont provider has no constructor invocation")
	}
	if c.entered {
		if c.returned {
			return nil
		}
		if c.stopped != nil {
			return c.stopped
		}
		return errors.New("FFont provider constructor is already active")
	}
	c.entered = true
	if c.provider == nil {
		return c.stop("receiver", errors.New("missing actual outer owner"))
	}

	c.provider.word8 = 0xff
	c.provider.resource = nil
	if c.source == nil {
		return c.stop("getMaxNumSymbols", errors.New("missing active SDK source"))
	}
	count, err := c.source.MaxNumSymbols()
	if err != nil {
		return c.stop("getMaxNumSymbols", err)
	}

	extent := uint32(count) * 4
	if c.allocate == nil {
		return c.stop("allocation", errors.New("missing raw allocation binding"))
	}
	c.memory, err = c.allocate(int(extent))
	if err != nil {
		return c.stop("allocation", err)
	}
	c.provider.ids = c.memory
	c.provider.idsStored = true
	c.returned = true
	return nil
}

type ffontSymbolRelease struct {
	memory   ffontSymbolMemory
	captured bool
	returned bool
}

func (c *ffontSymbolRelease) Run(destination *ffontSymbolMemory) error {
	if c == nil || destination == nil {
		return errors.New("FFont symbol terminal has no actual member")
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
