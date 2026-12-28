// SPDX-License-Identifier: MIT
package fstring

import (
	"encoding/binary"
	"errors"
)

type WideData struct {
	storage *block
	at      int
}

func BorrowWideData(memory Allocation, byteOffset int) WideData {
	if memory == nil {
		return WideData{}
	}
	return WideData{storage: &block{memory: memory}, at: byteOffset}
}

func (d WideData) IsNull() bool { return d.storage == nil }

func (d WideData) ReadAt(offset int, dst []byte) error {
	if d.storage == nil || d.storage.memory == nil {
		return ErrNull
	}
	return d.storage.memory.ReadAt(d.at+offset, dst)
}

func (d WideData) WriteAt(offset int, src []byte) error {
	if d.storage == nil || d.storage.memory == nil {
		return ErrNull
	}
	return d.storage.memory.WriteAt(d.at+offset, src)
}

func (d WideData) Address32() (uint32, error) {
	if d.storage == nil || d.storage.memory == nil {
		return 0, ErrNull
	}
	return d.storage.memory.Address32(d.at)
}

func (d WideData) Advance(units int32) WideData {
	d.at += int(units) * 2
	return d
}

func (d WideData) Allocation() Allocation {
	if d.storage == nil {
		return nil
	}
	return d.storage.memory
}

func (d WideData) word(offset int) (uint32, error) {
	if d.storage == nil || d.storage.memory == nil {
		return 0, ErrNull
	}
	return d.storage.memory.Read32LE(d.at + offset)
}

func (d WideData) storeWord(offset int, value uint32) error {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], value)
	return d.WriteAt(offset, b[:])
}

func (d WideData) unit(offset int) (uint16, error) {
	var b [2]byte
	if err := d.ReadAt(offset, b[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint16(b[:]), nil
}

func (d WideData) zero(offset int) error     { return d.WriteAt(offset, []byte{0, 0}) }
func (d WideData) Length() (uint32, error)   { return d.word(-4) }
func (d WideData) Capacity() (uint32, error) { return d.word(-8) }

func (d WideData) ReadCString() ([]uint16, error) {
	var result []uint16
	for offset := 0; ; offset += 2 {
		unit, err := d.unit(offset)
		if err != nil {
			return result, err
		}
		if unit == 0 {
			return result, nil
		}
		result = append(result, unit)
	}
}

func sameWideAddress(a, b WideData) (bool, error) {
	if a.IsNull() || b.IsNull() {
		return a.IsNull() && b.IsNull(), nil
	}
	x, err := a.Address32()
	if err != nil {
		return false, err
	}
	y, err := b.Address32()
	return x == y, err
}

type WideSlot struct{ Data WideData }

type WideOwner struct {
	allocate Allocate
	sentinel *block
	initErr  error
}

func NewWideOwner(allocate Allocate) (*WideOwner, error) {
	o := &WideOwner{allocate: allocate}
	if allocate == nil {
		o.initErr = errors.New("wide FString allocator is not bound")
		return o, o.initErr
	}
	memory, err := allocate(16)
	if memory != nil {
		o.sentinel = &block{memory: memory}
	}
	if err == nil && memory == nil {
		err = errors.New("wide FString sentinel allocation returned NULL")
	}
	if err == nil {

		var zeros [16]byte
		err = memory.WriteAt(0, zeros[:])
	}
	o.initErr = err
	return o, err
}

func (o *WideOwner) empty() (WideData, error) {
	if o == nil || o.sentinel == nil {
		return WideData{}, errors.New("wide FString shared sentinel is absent")
	}
	if o.initErr != nil {
		return WideData{}, o.initErr
	}
	return WideData{storage: o.sentinel, at: 12}, nil
}

func (o *WideOwner) NewSlot() (*WideSlot, error) {
	d, err := o.empty()
	if err != nil {
		return nil, err
	}
	return &WideSlot{Data: d}, nil
}

func (o *WideOwner) SentinelAllocation() Allocation {
	if o == nil || o.sentinel == nil {
		return nil
	}
	return o.sentinel.memory
}

func runWide(state *callState, invoke func() error) error {
	if state.entered {
		return state.previous()
	}
	state.entered = true
	state.err = invoke()
	state.finished = true
	return state.err
}

type WideStorageCall struct {
	state                       callState
	owner                       *WideOwner
	slot                        *WideSlot
	capacity                    int32
	old, allocated, destination WideData
	copied                      uint32
}

func (o *WideOwner) Storage(slot *WideSlot, capacity int32) *WideStorageCall {
	return &WideStorageCall{owner: o, slot: slot, capacity: capacity}
}
func (c *WideStorageCall) RetainedAllocation() Allocation {
	if c == nil {
		return nil
	}
	return c.allocated.Allocation()
}
func (c *WideStorageCall) Run() error {
	if c == nil {
		return ErrNull
	}
	return runWide(&c.state, c.run)
}
func (c *WideStorageCall) run() error {
	if c.capacity <= 0 {
		return nil
	}
	if c.slot == nil {
		return ErrNull
	}
	c.old = c.slot.Data
	capacity, err := c.old.Capacity()
	if err != nil {
		return err
	}
	if capacity == uint32(c.capacity) {
		return nil
	}
	if c.owner == nil || c.owner.allocate == nil {
		return errors.New("wide FString allocator is not bound")
	}
	memory, err := c.owner.allocate(int(uint32(c.capacity)*2 + 14))
	if memory != nil {
		c.allocated = BorrowWideData(memory, 12)
	}
	if err != nil {
		return err
	}
	if memory == nil {
		return errors.New("wide FString allocation returned NULL")
	}
	if err := c.allocated.storeWord(-12, 0); err != nil {
		return err
	}
	c.slot.Data = c.allocated
	if err := c.allocated.storeWord(-8, uint32(c.capacity)); err != nil {
		return err
	}
	length, err := c.old.Length()
	if err != nil {
		return err
	}
	if err := c.slot.Data.storeWord(-4, length); err != nil {
		return err
	}
	length, err = c.old.Length()
	if err != nil {
		return err
	}
	c.destination = c.slot.Data
	if int32(length) > 0 {
		count := length*2 + 2
		var b [4]byte
		for c.copied/4 < count/4 {
			if err := c.old.ReadAt(int(c.copied), b[:]); err != nil {
				return err
			}
			if err := c.destination.WriteAt(int(c.copied), b[:]); err != nil {
				return err
			}
			c.copied += 4
		}
		for c.copied < count {
			if err := c.old.ReadAt(int(c.copied), b[:1]); err != nil {
				return err
			}
			if err := c.destination.WriteAt(int(c.copied), b[:1]); err != nil {
				return err
			}
			c.copied++
		}
	} else {
		if err := c.destination.zero(0); err != nil {
			return err
		}
		c.copied = 2
	}
	return c.owner.release(c.old, false)
}

type WideResizeCall struct {
	state   callState
	owner   *WideOwner
	slot    *WideSlot
	length  int32
	storage *WideStorageCall
}

func wideCapacity(length uint32) int32 { return int32(((length*2+33)>>1)&0x7ffffff0) - 1 }
func (o *WideOwner) Resize(slot *WideSlot, length int32) *WideResizeCall {
	return &WideResizeCall{owner: o, slot: slot, length: length}
}
func (c *WideResizeCall) Storage() *WideStorageCall {
	if c == nil {
		return nil
	}
	return c.storage
}
func (c *WideResizeCall) Run() error {
	if c == nil {
		return ErrNull
	}
	return runWide(&c.state, c.run)
}
func (c *WideResizeCall) run() error {
	if c.length < 0 {
		return nil
	}
	if c.slot == nil {
		return ErrNull
	}
	current := c.slot.Data
	if c.length == 0 {
		length, err := current.Length()
		if err != nil {
			return err
		}
		if length == 0 {
			return nil
		}
		if err := current.zero(0); err != nil {
			return err
		}
		return c.slot.Data.storeWord(-4, 0)
	}
	capacity, err := current.Capacity()
	if err != nil {
		return err
	}
	if c.length > int32(capacity) {
		c.storage = c.owner.Storage(c.slot, wideCapacity(uint32(c.length)))
		if err := c.storage.Run(); err != nil {
			return err
		}
	}
	return c.slot.Data.storeWord(-4, uint32(c.length))
}

type WideCapacityCall struct {
	state    callState
	owner    *WideOwner
	slot     *WideSlot
	capacity int32
	storage  *WideStorageCall
}

func (o *WideOwner) Capacity(slot *WideSlot, capacity int32) *WideCapacityCall {
	return &WideCapacityCall{owner: o, slot: slot, capacity: capacity}
}
func (c *WideCapacityCall) Storage() *WideStorageCall {
	if c == nil {
		return nil
	}
	return c.storage
}
func (c *WideCapacityCall) Run() error {
	if c == nil {
		return ErrNull
	}
	return runWide(&c.state, c.run)
}
func (c *WideCapacityCall) run() error {
	if c.slot == nil {
		return ErrNull
	}
	empty, err := c.owner.empty()
	if err != nil {
		return err
	}
	c.slot.Data = empty
	if c.capacity <= 0 {
		return nil
	}
	length := (uint32(c.capacity)*2 + 1) >> 1
	if int32(length) <= 0 {
		return nil
	}
	capacity, err := empty.Capacity()
	if err != nil {
		return err
	}
	oldLength, err := empty.Length()
	if err != nil {
		return err
	}
	if int32(length) > int32(capacity) {
		c.storage = c.owner.Storage(c.slot, wideCapacity(length))
		if err := c.storage.Run(); err != nil {
			return err
		}
	}
	if err := c.slot.Data.storeWord(-4, length); err != nil {
		return err
	}
	return c.slot.Data.storeWord(-4, oldLength)
}

type WideReleaseCall struct {
	state callState
	owner *WideOwner
	data  WideData
}

func (o *WideOwner) Release(data WideData) *WideReleaseCall {
	return &WideReleaseCall{owner: o, data: data}
}
func (c *WideReleaseCall) RetainedData() WideData {
	if c == nil {
		return WideData{}
	}
	return c.data
}
func (c *WideReleaseCall) Run() error {
	if c == nil {
		return ErrNull
	}
	return runWide(&c.state, func() error { return c.owner.release(c.data, true) })
}
func (o *WideOwner) release(data WideData, allowZeroHeader bool) error {
	if data.storage == nil || data.storage.memory == nil {
		return ErrNull
	}
	header, err := data.storage.memory.Address32(data.at - 12)
	if err != nil {
		return err
	}
	if allowZeroHeader && header == 0 {
		return nil
	}
	empty, err := o.empty()
	if err != nil {
		return err
	}
	sentinel, err := empty.storage.memory.Address32(0)
	if err != nil {
		return err
	}
	if header == sentinel {
		return nil
	}
	return data.storage.memory.Release()
}
