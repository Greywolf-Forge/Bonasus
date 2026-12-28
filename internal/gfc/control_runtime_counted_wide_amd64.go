// SPDX-License-Identifier: MIT
package gfc

import (
	"encoding/binary"
	"errors"
	"fmt"

	"bonasusx5/internal/native32"
)

var errControlCountedWide = errors.New("GFC counted-wide value requires its actual cell, backing and shared pool")

type controlRuntimeCountedWideCell struct {
	memory  *native32.Allocation
	offset  int
	backing *native32.Allocation
}

func (c *controlRuntimeCountedWideCell) pointer() (uint32, error) {
	if c == nil || c.memory == nil {
		return 0, errControlCountedWide
	}
	return c.memory.Read32LE(c.offset)
}

func (c *controlRuntimeCountedWideCell) backingAt(address uint32) (*native32.Allocation, error) {
	if c == nil {
		return nil, errControlCountedWide
	}
	if address == 0 {
		if c.backing != nil {
			return nil, errControlCountedWide
		}
		return nil, nil
	}
	if c.backing == nil {
		return nil, errControlCountedWide
	}
	actual, err := c.backing.Address32(0)
	if err != nil {
		return nil, err
	}
	if actual != address {
		return nil, errControlCountedWide
	}
	return c.backing, nil
}

func (c *controlRuntimeCountedWideCell) load() (*native32.Allocation, uint32, error) {
	address, err := c.pointer()
	if err != nil {
		return nil, 0, err
	}
	backing, err := c.backingAt(address)
	return backing, address, err
}

func (c *controlRuntimeCountedWideCell) store(backing *native32.Allocation) error {
	if c == nil || c.memory == nil {
		return errControlCountedWide
	}
	var address uint32
	var err error
	if backing != nil {
		address, err = backing.Address32(0)
		if err != nil {
			return err
		}
	}
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], address)
	if err := c.memory.WriteAt(c.offset, raw[:]); err != nil {
		return err
	}
	c.backing = backing
	return nil
}

type controlRuntimeCountedWidePool struct {
	empty    *native32.Allocation
	allocate func(uint32) (*native32.Allocation, error)
	free     func(*native32.Allocation) error
}

func (p *controlRuntimeCountedWidePool) emptyAddress() (uint32, error) {
	if p == nil || p.empty == nil || p.allocate == nil || p.free == nil {
		return 0, errControlCountedWide
	}
	return p.empty.Address32(0)
}

type controlRuntimeCountedWideAssign struct {
	pool     *controlRuntimeCountedWidePool
	dst, src *controlRuntimeCountedWideCell
	step     uint8
	active   bool

	old, empty                  *native32.Allocation
	captured, emptyPointer      uint32
	sourcePointer, length       uint32
	lengthBacking, copySource   *native32.Allocation
	copyBytes, allocBytes       uint32
	allocated                   *native32.Allocation
	allocEntered, allocReturned bool
	allocError                  error
}

func (f *controlRuntimeCountedWideAssign) Run() error {
	if f == nil || f.active {
		return errControlCountedWide
	}
	f.active = true
	defer func() { f.active = false }()
	for f.step < 13 {
		var err error
		switch f.step {
		case 0:
			f.captured, err = f.dst.pointer()
		case 1:
			var sourceAddress uint32
			sourceAddress, err = f.src.pointer()
			if err == nil && f.captured == sourceAddress {
				f.step = 13
				continue
			}
		case 2:
			f.emptyPointer, err = f.pool.emptyAddress()
			if err == nil {
				f.empty = f.pool.empty
			}
		case 3:
			if f.captured != f.emptyPointer {
				if f.old == nil {
					f.old, err = f.dst.backingAt(f.captured)
					if err != nil {
						return err
					}
				}
				err = f.pool.free(f.old)
			}
		case 4:
			err = f.dst.store(f.empty)
		case 5:
			f.sourcePointer, err = f.src.pointer()
		case 6:
			if f.lengthBacking == nil {
				f.lengthBacking, err = f.src.backingAt(f.sourcePointer)
				if err != nil {
					return err
				}
			}
			f.length, err = f.lengthBacking.Read32LE(0)
		case 7:

			if f.length == 0 {
				f.step = 13
				continue
			}
			total := uint64(f.length)*2 + 8
			rounded := (total + 7) &^ uint64(7)
			if rounded > uint64(^uint32(0)) {
				return fmt.Errorf("%w: source count %d exceeds admitted physical span", errControlCountedWide, f.length)
			}
			f.copyBytes, f.allocBytes = uint32(total), uint32(rounded)
		case 8:
			if f.allocEntered && !f.allocReturned {
				return fmt.Errorf("%w: allocation has not returned", errControlCountedWide)
			}
			if !f.allocEntered {
				f.allocEntered = true
				func() {
					defer func() {
						if cause := recover(); cause != nil {
							f.allocError = fmt.Errorf("%w: allocation interrupted: %v", errControlCountedWide, cause)
						}
					}()
					f.allocated, f.allocError = f.pool.allocate(f.allocBytes)
					f.allocReturned = true
				}()
			}
			if f.allocError != nil {
				return f.allocError
			}
		case 9:

			err = f.dst.store(f.allocated)
			if err == nil && f.allocated == nil {
				f.step = 13
				continue
			}
		case 10:
			f.sourcePointer, err = f.src.pointer()
		case 11:
			if f.copySource == nil {
				f.copySource, err = f.src.backingAt(f.sourcePointer)
				if err != nil {
					return err
				}
			}
			err = f.allocated.CopyFrom(0, f.copySource, 0, int(f.copyBytes))
		case 12:

		}
		if err != nil {
			return err
		}
		f.step++
	}
	return nil
}

type controlRuntimeCountedWideRelease struct {
	pool         *controlRuntimeCountedWidePool
	slot         *controlRuntimeCountedWideCell
	step         uint8
	active       bool
	captured     uint32
	backing      *native32.Allocation
	emptyPointer uint32
}

func (f *controlRuntimeCountedWideRelease) Run() error {
	if f == nil || f.active {
		return errControlCountedWide
	}
	f.active = true
	defer func() { f.active = false }()
	for f.step < 4 {
		var err error
		switch f.step {
		case 0:
			f.captured, err = f.slot.pointer()
		case 1:
			f.emptyPointer, err = f.pool.emptyAddress()
			if err == nil && f.captured == f.emptyPointer {
				f.step = 4
				continue
			}
		case 2:
			f.backing, err = f.slot.backingAt(f.captured)
		case 3:
			err = f.pool.free(f.backing)
		}
		if err != nil {
			return err
		}
		f.step++
	}
	return nil
}
