// SPDX-License-Identifier: MIT

package fstring

import (
	"encoding/binary"
	"errors"
	"fmt"
)

var (
	ErrNull       = errors.New("FString reached an unbound data reference")
	ErrActiveCall = errors.New("FString call is already active")
)

type Allocation interface {
	ReadAt(offset int, dst []byte) error
	WriteAt(offset int, src []byte) error
	Read32LE(offset int) (uint32, error)
	Address32(offset int) (uint32, error)
	Size() int
	Release() error
}

type Allocate func(size int) (Allocation, error)

type block struct{ memory Allocation }

type Data struct{ storage *block }

func (d Data) IsNull() bool { return d.storage == nil }

func (d Data) ReadAt(offset int, dst []byte) error {
	if d.storage == nil || d.storage.memory == nil {
		return ErrNull
	}
	return d.storage.memory.ReadAt(12+offset, dst)
}

func (d Data) WriteAt(offset int, src []byte) error {
	if d.storage == nil || d.storage.memory == nil {
		return ErrNull
	}
	return d.storage.memory.WriteAt(12+offset, src)
}

func (d Data) word(offset int) (uint32, error) {
	if d.storage == nil || d.storage.memory == nil {
		return 0, ErrNull
	}
	return d.storage.memory.Read32LE(12 + offset)
}

func (d Data) storeWord(offset int, value uint32) error {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], value)
	return d.WriteAt(offset, b[:])
}

func (d Data) Address32() (uint32, error) {
	if d.storage == nil || d.storage.memory == nil {
		return 0, ErrNull
	}
	return d.storage.memory.Address32(12)
}

type Slot struct{ Data Data }

type Owner struct {
	allocate Allocate
	sentinel *block
	initErr  error
}

func NewOwner(allocate Allocate) (*Owner, error) {
	o := &Owner{allocate: allocate}
	if allocate == nil {
		o.initErr = errors.New("FString allocator is not bound")
		return o, o.initErr
	}
	memory, err := allocate(16)
	if memory != nil {
		o.sentinel = &block{memory: memory}
	}
	if err == nil && memory == nil {
		err = errors.New("FString sentinel allocation returned NULL")
	}
	if err == nil {
		var zeros [16]byte
		err = memory.WriteAt(0, zeros[:])
	}
	o.initErr = err
	return o, err
}

func (o *Owner) NewSlot() (*Slot, error) {
	if o == nil || o.sentinel == nil {
		return nil, errors.New("FString shared sentinel is absent")
	}
	if o.initErr != nil {
		return nil, o.initErr
	}
	return &Slot{Data: Data{storage: o.sentinel}}, nil
}

func (o *Owner) SentinelAllocation() Allocation {
	if o == nil || o.sentinel == nil {
		return nil
	}
	return o.sentinel.memory
}

func (o *Owner) ReleaseData(data Data) error {
	if data.storage == nil || data.storage.memory == nil {
		return ErrNull
	}
	if o == nil || o.sentinel == nil {
		return errors.New("FString sentinel comparison is unbound")
	}
	header, err := data.storage.memory.Address32(0)
	if err != nil {
		return err
	}
	if header == 0 || data.storage == o.sentinel {
		return nil
	}
	return data.storage.memory.Release()
}

type callState struct {
	entered, finished bool
	err               error
}

func (s *callState) previous() error {
	if !s.finished {
		return ErrActiveCall
	}
	return s.err
}

type StorageCall struct {
	state           callState
	owner           *Owner
	slot            *Slot
	capacity        int32
	old, allocated  Data
	copyDestination Data
	copied          uint32
}

func (o *Owner) Storage(slot *Slot, capacity int32) *StorageCall {
	return &StorageCall{owner: o, slot: slot, capacity: capacity}
}

func (c *StorageCall) Run() error {
	if c == nil {
		return errors.New("FString storage call is absent")
	}
	if c.state.entered {
		return c.state.previous()
	}
	c.state.entered = true
	c.state.err = c.run()
	c.state.finished = true
	return c.state.err
}

func (c *StorageCall) RetainedAllocation() Allocation {
	if c == nil || c.allocated.storage == nil {
		return nil
	}
	return c.allocated.storage.memory
}

func (c *StorageCall) run() error {

	if c.capacity <= 0 {
		return nil
	}
	if c.slot == nil {
		return ErrNull
	}
	c.old = c.slot.Data
	oldCapacity, err := c.old.word(-8)
	if err != nil {
		return err
	}
	if oldCapacity == uint32(c.capacity) {
		return nil
	}
	if c.owner == nil || c.owner.allocate == nil {
		return errors.New("FString allocator is not bound")
	}
	memory, err := c.owner.allocate(int(uint32(c.capacity) + 13))
	if memory != nil {
		c.allocated = Data{storage: &block{memory: memory}}
	}
	if err != nil {
		return err
	}
	if memory == nil {
		return errors.New("FString allocation returned NULL")
	}

	if err := c.allocated.storeWord(-12, 0); err != nil {
		return err
	}
	c.slot.Data = c.allocated
	if err := c.allocated.storeWord(-8, uint32(c.capacity)); err != nil {
		return err
	}
	length, err := c.old.word(-4)
	if err != nil {
		return err
	}
	if err := c.slot.Data.storeWord(-4, length); err != nil {
		return err
	}
	length, err = c.old.word(-4)
	if err != nil {
		return err
	}
	c.copyDestination = c.slot.Data
	if int32(length) > 0 {
		count := length + 1
		var bytes [4]byte
		for c.copied+4 <= count {
			if err := c.old.ReadAt(int(c.copied), bytes[:]); err != nil {
				return err
			}
			if err := c.copyDestination.WriteAt(int(c.copied), bytes[:]); err != nil {
				return err
			}
			c.copied += 4
		}
		for c.copied < count {
			if err := c.old.ReadAt(int(c.copied), bytes[:1]); err != nil {
				return err
			}
			if err := c.copyDestination.WriteAt(int(c.copied), bytes[:1]); err != nil {
				return err
			}
			c.copied++
		}
	} else {
		if err := c.copyDestination.WriteAt(0, []byte{0}); err != nil {
			return err
		}
		c.copied = 1
	}

	if c.owner.sentinel == nil {
		return errors.New("FString shared sentinel is absent")
	}
	if c.old.storage != c.owner.sentinel {
		if c.old.storage == nil {
			return ErrNull
		}
		if err := c.old.storage.memory.Release(); err != nil {
			return err
		}
	}
	return nil
}

func (d Data) ReadCString() ([]byte, error) {
	var result []byte
	var b [1]byte
	for offset := 0; ; offset++ {
		if err := d.ReadAt(offset, b[:]); err != nil {
			return result, err
		}
		if b[0] == 0 {
			return result, nil
		}
		result = append(result, b[0])
	}
}

func reached(stage string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("FString %s: %w", stage, err)
}
