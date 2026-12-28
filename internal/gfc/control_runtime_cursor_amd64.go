// SPDX-License-Identifier: MIT
package gfc

import (
	"encoding/binary"
	"errors"
	"fmt"

	"bonasusx5/internal/native32"
)

var errControlRuntimeCursor = errors.New("GCursor requires its live physical owner")

type ControlRuntimeCursorDestroyResult struct {
	Normal bool
	Value  bool
}
type ControlRuntimeCursorDevice interface {
	CheckCursorThread() error
	DestroyCursor(uint32) (ControlRuntimeCursorDestroyResult, error)
}

type ControlRuntimeCursor struct {
	self                *ControlRuntimeCursor
	memory              *native32.Allocation
	device              ControlRuntimeCursorDevice
	constructed, active bool
	native              uint32
	release             *controlRuntimeGObjectRelease
	terminal            *controlRuntimeCursorTerminal
}

type controlRuntimeCursorWords struct{ memory *native32.Allocation }

func (w controlRuntimeCursorWords) ReadConstructorWord(off uint32) (uint32, error) {
	return w.memory.Read32LE(int(off))
}
func (w controlRuntimeCursorWords) StoreConstructorWord(off, value uint32) error {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], value)
	return w.memory.WriteAt(int(off), b[:])
}
func (c *ControlRuntimeCursor) word(off uint32, value uint32) error {
	return (controlRuntimeCursorWords{c.memory}).StoreConstructorWord(off, value)
}

func NewControlRuntimeCursor(device ControlRuntimeCursorDevice) (*ControlRuntimeCursor, error) {
	if device == nil {
		return nil, errControlRuntimeCursor
	}
	if err := device.CheckCursorThread(); err != nil {
		return nil, err
	}
	a, err := native32.NewAllocation(0x40)
	if a == nil {
		return nil, err
	}
	c := &ControlRuntimeCursor{memory: a, device: device}
	c.self = c
	if err != nil {
		return c, err
	}
	for _, p := range [...][2]uint32{{8, 0x56471e89}, {12, 0x9fe1234a}} {
		if err := c.word(p[0], p[1]); err != nil {
			return c, err
		}
	}
	if err := constructControlRuntimeConstructorBase(controlRuntimeCursorWords{a}); err != nil {
		return c, err
	}
	for _, p := range [...][2]uint32{
		{0, 0xab8e68}, {4, 0xab8e60}, {0x30, 0}, {0x34, 0}, {0x18, 0}, {0x1c, 0},
		{0x28, 0xffffffff}, {0x2c, 0xffffffff}, {0x20, 0}, {0x24, 0}, {0x3c, 0}, {0x38, 0}, {0x14, 0},
	} {
		if err := c.word(p[0], p[1]); err != nil {
			return c, err
		}
	}
	c.constructed = true
	return c, nil
}

func (c *ControlRuntimeCursor) available() error {
	if c == nil || c.self != c || c.memory == nil || !c.constructed || c.active || c.release != nil {
		return errControlRuntimeCursor
	}
	return c.device.CheckCursorThread()
}

func (c *ControlRuntimeCursor) AdoptNativeHandle(handle uint64) error {
	if err := c.available(); err != nil {
		return err
	}
	if handle == 0 || handle > uint64(^uint32(0)) {
		return errors.New("cursor handle does not fit its physical DWORD")
	}
	actual, err := c.memory.Read32LE(0x38)
	if err != nil {
		return err
	}
	if actual != 0 || c.native != 0 {
		return errors.New("cursor already owns a native handle")
	}
	if err := c.word(0x38, uint32(handle)); err != nil {
		return err
	}
	c.native = uint32(handle)
	return nil
}

func (c *ControlRuntimeCursor) ActualAddress() (uint32, error) {
	if err := c.available(); err != nil {
		return 0, err
	}
	return c.memory.Address32(0)
}

func (c *ControlRuntimeCursor) NativeHandle(index uint32) (uint32, error) {
	if err := c.available(); err != nil {
		return 0, err
	}
	table, err := c.memory.Read32LE(0)
	if err != nil {
		return 0, err
	}
	if table != 0xab8e68 {
		return 0, errControlRuntimeCursor
	}
	if index > 1 {
		return 0, nil
	}
	return c.memory.Read32LE(0x38 + int(index)*4)
}

func (c *ControlRuntimeCursor) Retire() error {
	return c.retireWithStorage((*native32.Allocation).Release)
}
func (c *ControlRuntimeCursor) retireWithStorage(free func(*native32.Allocation) error) error {
	if c == nil || c.memory == nil {
		return nil
	}
	if c.self != c || c.active || free == nil {
		return errControlRuntimeCursor
	}
	if err := c.device.CheckCursorThread(); err != nil {
		return err
	}
	if !c.constructed {
		if err := free(c.memory); err != nil {
			return err
		}
		c.memory = nil
		return nil
	}
	if c.release == nil {
		for _, p := range [...][2]uint32{{0, 0xab8e68}, {4, 0xab8e60}, {8, 1}, {12, 0xbebc84}, {0x10, 0}, {0x30, 0}, {0x34, 0}, {0x38, c.native}} {
			value, err := c.memory.Read32LE(int(p[0]))
			if err != nil || value != p[1] {
				return errors.Join(err, fmt.Errorf("cursor bank terminal has unbound word +%x", p[0]))
			}
		}
		c.release = &controlRuntimeGObjectRelease{}
	}
	c.active = true
	defer func() { c.active = false }()
	return c.release.resume(controlRuntimeCursorWords{c.memory}, func(table uint32) error {
		if c.terminal == nil {
			if table != 0xab8e68 {
				return errors.New("cursor current primary terminal is not bound")
			}
			c.terminal = &controlRuntimeCursorTerminal{}
		}
		return c.terminal.resume(c, free)
	})
}

type controlRuntimeCursorCleanup struct {
	step   uint8
	value  uint32
	result bool
}

func (f *controlRuntimeCursorCleanup) resume(c *ControlRuntimeCursor) error {
	stores := [...][2]uint32{{0x14, 0}, {0x28, 0xffffffff}, {0x2c, 0xffffffff}, {0x20, 0}, {0x24, 0}, {0x18, 0}, {0x1c, 0}}
	for f.step < 17 {
		var err error
		if f.step < 7 {
			p := stores[f.step]
			err = c.word(p[0], p[1])
		} else {
			switch f.step {
			case 7:
				f.value, err = c.memory.Read32LE(0x30)
			case 8:
				f.result = true
				if f.value != 0 {
					return errors.New("cursor resource30 terminal is not bound")
				}
			case 9:
				err = c.word(0x30, 0)
			case 10:
				f.value, err = c.memory.Read32LE(0x34)
			case 11:
				if f.value != 0 {
					return errors.New("cursor resource34 terminal is not bound")
				}
			case 12:
				err = c.word(0x34, 0)
			case 13:
				f.value, err = c.memory.Read32LE(0x38)
			case 14:
				if f.value == 0 {
					f.step = 16
					continue
				}
				if f.value != c.native {
					return errors.New("cursor has no bound native destruction obligation")
				}
				var returned ControlRuntimeCursorDestroyResult
				returned, err = c.device.DestroyCursor(f.value)
				if returned.Normal {
					f.result = returned.Value
					c.native = 0
					f.step = 15
				}
				if err != nil {
					return err
				}
				if !returned.Normal {
					return errors.New("cursor destroy has not returned")
				}
				continue
			case 15:
				err = c.word(0x38, 0)
			case 16:
				err = c.word(0x3c, 0)
			}
		}
		if err != nil {
			return err
		}
		f.step++
	}
	return nil
}

type controlRuntimeCursorTerminal struct {
	step    uint8
	value   uint32
	cleanup controlRuntimeCursorCleanup
}

func (f *controlRuntimeCursorTerminal) resume(c *ControlRuntimeCursor, free func(*native32.Allocation) error) error {
	for f.step < 10 {
		var err error
		switch f.step {
		case 0:
			err = c.word(0, 0xab8e68)
		case 1:
			err = c.word(4, 0xab8e60)
		case 2:
			err = f.cleanup.resume(c)
		case 3:
			f.value, err = c.memory.Read32LE(0x34)
		case 4:
			if f.value != 0 {
				return errors.New("cursor post-cleanup resource34 is not bound")
			}
		case 5:
			f.value, err = c.memory.Read32LE(0x30)
		case 6:
			if f.value != 0 {
				return errors.New("cursor post-cleanup resource30 is not bound")
			}
		case 7:
			f.value, err = c.memory.Read32LE(0x10)
		case 8:
			if f.value != 0 {
				return errors.New("cursor base callback link is not bound")
			}

			base := &controlRuntimeCursorNullBase{memory: c.memory}
			err = disposeControlRuntimeCallbackState(base)
			err = errors.Join(err, base.err)
		case 9:
			err = free(c.memory)
			if err == nil {
				c.memory = nil
			}
		}
		if err != nil {
			return err
		}
		f.step++
	}
	return nil
}

type controlRuntimeCursorNullBase struct {
	memory *native32.Allocation

	words controlRuntimeConstructorWords
	err   error
}

func (*controlRuntimeCursorNullBase) CallbackStateLink10() controlRuntimeCallbackStateLink {
	return nil
}
func (s *controlRuntimeCursorNullBase) StoreCallbackStateWord(off, value uint32) {
	if s.err == nil {
		words := s.words
		if words == nil {
			words = controlRuntimeCursorWords{s.memory}
		}
		s.err = words.StoreConstructorWord(off, value)
	}
}
