// SPDX-License-Identifier: MIT
package gfc

import (
	"encoding/binary"
	"errors"

	"bonasusx5/internal/native32"
)

var errControlRuntimeNative4C = errors.New("native4C requires its actual live allocation, source table and borrowed renderer storage")

type controlRuntimeNative4C struct {
	memory *native32.Allocation
	ctor   controlRuntimeNative4CConstructor
}

type controlRuntimeNative4CConstructor struct {
	started, returned bool
	step              uint8
	renderer          *native32.Allocation
	rectangle         controlRuntimeConstructorWords
	width, height     uint32
	value, edge       uint32
	facet, renderer32 uint32
}

func allocateControlRuntimeNative4C() (*controlRuntimeNative4C, error) {
	memory, err := native32.NewAllocation(0x4c)
	if memory == nil {
		return nil, err
	}
	return &controlRuntimeNative4C{memory: memory}, err
}

func (n *controlRuntimeNative4C) beginConstructor(renderer *native32.Allocation, width, height int32, rectangle controlRuntimeConstructorWords) error {
	if n == nil || n.memory == nil || n.ctor.started {
		return errControlRuntimeNative4C
	}
	n.ctor = controlRuntimeNative4CConstructor{
		started: true, renderer: renderer, rectangle: rectangle,
		width: uint32(width), height: uint32(height),
	}
	return n.resumeConstructor()
}

func (n *controlRuntimeNative4C) storeWord(offset int, value uint32) error {
	var bits [4]byte
	binary.LittleEndian.PutUint32(bits[:], value)
	return n.memory.WriteAt(offset, bits[:])
}

func (n *controlRuntimeNative4C) resumeConstructor() error {
	if n == nil || n.memory == nil || !n.ctor.started {
		return errControlRuntimeNative4C
	}
	c := &n.ctor
	for !c.returned {
		var err error
		switch c.step {
		case 0:
			err = n.storeWord(0x0c, 0)
		case 1:
			err = n.storeWord(0x08, 0)
		case 2:
			err = n.storeWord(0x28, 0xac1aa0)
		case 3:

			var address uint32
			if c.renderer != nil {
				address, err = c.renderer.Address32(0)
			}
			if err == nil {
				err = n.storeWord(0x04, address)
			}
		case 4:
			err = n.storeWord(0x00, 0xac1b0c)
		case 5:
			err = n.storeWord(0x28, 0xac1b04)
		case 6:
			err = n.storeWord(0x14, 0)
		case 7:
			err = n.storeWord(0x24, 0)
		case 8:
			err = n.storeWord(0x10, 1)
		case 9:
			err = n.storeWord(0x18, 1)
		case 10:
			err = n.storeWord(0x1c, c.width)
		case 11:
			err = n.storeWord(0x20, c.height)
		case 12:
			err = n.storeWord(0x2c, 0)
		case 13:
			if c.rectangle == nil {
				return errControlRuntimeNative4C
			}
			c.value, err = c.rectangle.ReadConstructorWord(0)
		case 14:
			err = n.storeWord(0x30, c.value)
		case 15:
			c.value, err = c.rectangle.ReadConstructorWord(4)
		case 16:
			err = n.storeWord(0x34, c.value)
		case 17:
			c.edge, err = c.rectangle.ReadConstructorWord(0)
		case 18:
			var right uint32
			right, err = c.rectangle.ReadConstructorWord(8)
			if err == nil {
				c.value = right - c.edge + 1
			}
		case 19:
			err = n.storeWord(0x38, c.value)
		case 20:
			c.edge, err = c.rectangle.ReadConstructorWord(4)
		case 21:
			var bottom uint32
			bottom, err = c.rectangle.ReadConstructorWord(0x0c)
			if err == nil {
				c.value = bottom - c.edge + 1
			}
		case 22:
			err = n.storeWord(0x3c, c.value)
		case 23:
			err = n.storeWord(0x40, 0)
		case 24:
			err = n.storeWord(0x44, 0x3f800000)
		case 25:

			var table uint32
			table, err = n.memory.Read32LE(0x28)
			if err == nil && table != 0xac1b04 {
				return errControlRuntimeNative4C
			}
			if err == nil {
				c.facet, err = n.memory.Address32(0x28)
			}
			if err == nil {
				_, err = n.facetOwner(c.facet)
			}
		case 26:

			c.renderer32, err = n.memory.Read32LE(0x04)
		case 27:

			if c.renderer == nil {
				return errControlRuntimeNative4C
			}
			var address, current uint32
			address, err = c.renderer.Address32(0)
			if err == nil && address != c.renderer32 {
				return errControlRuntimeNative4C
			}
			if err == nil {
				current, err = c.renderer.Read32LE(0x20)
			}
			if err == nil && current != c.facet {
				c.step = 29
				continue
			}
		case 28:
			err = c.renderer.WriteAt(0x7a, []byte{1})
		case 29:
			err = n.memory.WriteAt(0x49, []byte{0})
		case 30:
			err = n.memory.WriteAt(0x48, []byte{0})
		case 31:
			c.returned = true
			c.rectangle = nil
			continue
		default:
			return errControlRuntimeNative4C
		}
		if err != nil {
			return err
		}
		c.step++
	}
	return nil
}

func (n *controlRuntimeNative4C) facetOwner(facet uint32) (*controlRuntimeNative4C, error) {
	if n == nil || n.memory == nil {
		return nil, errControlRuntimeNative4C
	}
	actual, err := n.memory.Address32(0x28)
	if err != nil {
		return nil, err
	}
	if facet != actual {
		return nil, errControlRuntimeNative4C
	}
	return n, nil
}

type controlRuntimeNative4CByteCostCall struct {
	memory *native32.Allocation
	height uint32
	value  uint32
	step   uint8
}

func (n *controlRuntimeNative4C) beginSourceByteCostCall() controlRuntimeNative4CByteCostCall {
	if n == nil {
		return controlRuntimeNative4CByteCostCall{}
	}
	return controlRuntimeNative4CByteCostCall{memory: n.memory}
}

func (c *controlRuntimeNative4CByteCostCall) resume() (uint32, error) {
	if c == nil || c.memory == nil {
		return 0, errControlRuntimeNative4C
	}
	if c.step == 0 {
		height, err := c.memory.Read32LE(0x20)
		if err != nil {
			return 0, err
		}
		c.height = height
		c.step = 1
	}
	if c.step == 1 {
		width, err := c.memory.Read32LE(0x1c)
		if err != nil {
			return 0, err
		}
		c.value = c.height * width << 2
		c.step = 2
	}
	if c.step != 2 {
		return 0, errControlRuntimeNative4C
	}
	return c.value, nil
}

func (n *controlRuntimeNative4C) sourceByteCost() (uint32, error) {
	call := n.beginSourceByteCostCall()
	return call.resume()
}
