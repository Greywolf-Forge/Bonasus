// SPDX-License-Identifier: MIT
package crtlocale

import (
	"encoding/binary"
	"fmt"

	"bonasusx5/internal/native32"
)

type block struct {
	memory  *native32.Allocation
	address uint32
	freed   bool
	mbInfo  bool
}

func (p *Process) allocate(size int, zero bool) (*native32.Allocation, error) {
	a, err := native32.NewAllocation(size)
	if a != nil {
		b := &block{memory: a}
		p.blocks = append(p.blocks, b)
		b.address, _ = a.Address32(0)
	}
	if err != nil {
		return a, err
	}
	if zero {
		err = a.WriteAt(0, make([]byte, size))
	}
	return a, err
}

func write32(a *native32.Allocation, at int, value uint32) error {
	var data [4]byte
	binary.LittleEndian.PutUint32(data[:], value)
	return a.WriteAt(at, data[:])
}

func address(a *native32.Allocation) (uint32, error) {
	if a == nil {
		return 0, nil
	}
	return a.Address32(0)
}

func (p *Process) resolve(pointer uint32, size int) (*native32.Allocation, int, error) {
	if pointer == 0 {
		return nil, 0, ErrUnbound
	}
	for i := len(p.blocks) - 1; i >= 0; i-- {
		b := p.blocks[i]
		if b.address == 0 || pointer < b.address {
			continue
		}
		offset := uint64(pointer) - uint64(b.address)
		if offset >= uint64(b.memory.Size()) {
			continue
		}
		if b.freed {
			return nil, 0, native32.ErrReleased
		}
		if size < 0 || uint64(size) > uint64(b.memory.Size())-offset {
			return nil, 0, fmt.Errorf("CRT range at %#x exceeds its owner", pointer)
		}
		return b.memory, int(offset), nil
	}
	return nil, 0, fmt.Errorf("%w: %#x", ErrForeignAddress, pointer)
}

func (p *Process) read(pointer uint32, at int) (uint32, error) {
	if at < 0 || uint64(pointer)+uint64(at) > uint64(^uint32(0)) {
		return 0, ErrForeignAddress
	}
	a, offset, err := p.resolve(pointer+uint32(at), 4)
	if err != nil {
		return 0, err
	}
	return a.Read32LE(offset)
}

func (p *Process) adjust(pointer uint32, at int, delta uint32) error {
	value, err := p.read(pointer, at)
	if err != nil {
		return err
	}
	a, offset, err := p.resolve(pointer+uint32(at), 4)
	if err != nil {
		return err
	}
	return write32(a, offset, value+delta)
}

func (p *Process) free(pointer uint32) error {
	if pointer == 0 {
		return nil
	}
	for i := len(p.blocks) - 1; i >= 0; i-- {
		b := p.blocks[i]
		if b.address != pointer {
			continue
		}
		if b.freed {
			return native32.ErrReleased
		}
		if err := b.memory.Release(); err != nil {
			return err
		}
		b.freed = true
		return nil
	}
	return fmt.Errorf("%w: free base %#x", ErrForeignAddress, pointer)
}

func (p *Process) dropReferences(state uint32, update bool) error {
	var first uint32
	var err error
	if update {
		first, err = p.read(state, 0x2c)
		if err != nil {
			return err
		}
	}
	if err = p.adjust(state, 0, ^uint32(0)); err != nil {
		return err
	}
	if !update {
		first, err = p.read(state, 0x2c)
		if err != nil {
			return err
		}
	}
	if first != 0 {
		if err = p.adjust(first, 0, ^uint32(0)); err != nil {
			return err
		}
	}
	for _, at := range []int{0x34, 0x30, 0x40} {
		pointer, err := p.read(state, at)
		if err != nil {
			return err
		}
		if pointer != 0 {
			if err = p.adjust(pointer, 0, ^uint32(0)); err != nil {
				return err
			}
		}
	}
	pointer, err := p.read(state, 0x4c)
	if err != nil {
		return err
	}
	return p.adjust(pointer, 0xb4, ^uint32(0))
}

func (p *Process) retainCurrent() error {
	state, err := p.current.Read32LE(0)
	if err != nil {
		return err
	}
	if err = p.adjust(state, 0, 1); err != nil {
		return err
	}
	state, err = p.current.Read32LE(0)
	if err != nil {
		return err
	}
	for _, at := range []int{0x2c, 0x34, 0x30, 0x40} {
		pointer, err := p.read(state, at)
		if err != nil {
			return err
		}
		if pointer != 0 {
			if err = p.adjust(pointer, 0, 1); err != nil {
				return err
			}
			state, err = p.current.Read32LE(0)
			if err != nil {
				return err
			}
		}
	}
	pointer, err := p.read(state, 0x4c)
	if err != nil {
		return err
	}
	return p.adjust(pointer, 0xb4, 1)
}

func (p *Process) releaseCounter(state uint32, at int) (bool, error) {
	pointer, err := p.read(state, at)
	if err != nil {
		return false, err
	}

	if at == 0x40 {
		current, err := p.globals.Read32LE(at)
		if err != nil || pointer == current {
			return false, err
		}
	}
	if pointer == 0 {
		return false, nil
	}
	count, err := p.read(pointer, 0)
	if err != nil || count != 0 {
		return false, err
	}
	if at != 0x40 {
		current, err := p.globals.Read32LE(at)
		if err != nil || pointer == current {
			return false, err
		}
	}
	return true, p.free(pointer)
}

func (p *Process) releaseFields(payload uint32, offsets []int) error {
	if payload == 0 {
		return nil
	}
	for _, at := range offsets {
		pointer, err := p.read(payload, at)
		if err != nil {
			return err
		}
		current, err := p.globals.Read32LE(0x38)
		if err != nil {
			return err
		}
		shared, err := p.read(current, at)
		if err != nil {
			return err
		}
		if pointer == shared {
			continue
		}
		initial, err := p.staticFields.Read32LE(at)
		if err != nil {
			return err
		}
		if pointer != initial {
			if err = p.free(pointer); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *Process) releaseState(state uint32) error {
	payload, err := p.read(state, 0x3c)
	if err != nil {
		return err
	}
	current, err := p.globals.Read32LE(0x3c)
	if err != nil {
		return err
	}
	if payload != current && payload != 0 {
		counter, err := p.read(state, 0x2c)
		if err != nil {
			return err
		}
		count, err := p.read(counter, 0)
		if err != nil {
			return err
		}
		if count == 0 {
			released, err := p.releaseCounter(state, 0x34)
			if err != nil {
				return err
			}
			if released {
				payload, err = p.read(state, 0x3c)
				if err != nil {
					return err
				}
				if err = p.releaseFields(payload, []int{0xc, 0x10, 0x14, 0x18, 0x1c, 0x20, 0x24}); err != nil {
					return err
				}
			}
			released, err = p.releaseCounter(state, 0x30)
			if err != nil {
				return err
			}
			if released {
				payload, err = p.read(state, 0x3c)
				if err != nil {
					return err
				}
				if err = p.releaseFields(payload, []int{0, 4, 8}); err != nil {
					return err
				}
			}
			counter, err = p.read(state, 0x2c)
			if err != nil {
				return err
			}
			if err = p.free(counter); err != nil {
				return err
			}
			payload, err = p.read(state, 0x3c)
			if err != nil {
				return err
			}
			if err = p.free(payload); err != nil {
				return err
			}
		}
	}
	released, err := p.releaseCounter(state, 0x40)
	if err != nil {
		return err
	}
	if released {
		interior, err := p.read(state, 0x44)
		if err != nil {
			return err
		}
		if err = p.free(interior - 0xfe); err != nil {
			return err
		}
	}
	payload, err = p.read(state, 0x50)
	if err != nil {
		return err
	}
	current, err = p.globals.Read32LE(0x50)
	if err != nil {
		return err
	}
	if payload != current && payload != 0 {
		count, err := p.read(payload, 0xb4)
		if err != nil {
			return err
		}
		if count == 0 {

			offsets := []int{4, 8, 12, 16, 20, 24, 0, 32, 36, 40, 44, 48, 52, 28}
			for at := 0x38; at <= 0xa8; at += 4 {
				offsets = append(offsets, at)
			}
			for _, at := range offsets {
				pointer, err := p.read(payload, at)
				if err != nil {
					return err
				}
				if err = p.free(pointer); err != nil {
					return err
				}
			}
			payload, err = p.read(state, 0x50)
			if err != nil {
				return err
			}
			if err = p.free(payload); err != nil {
				return err
			}
		}
	}
	return p.free(state)
}

func (p *Process) releaseMappings() error {

	for i := len(p.blocks) - 1; i >= 0; i-- {
		b := p.blocks[i]
		if b.freed {
			continue
		}
		if err := b.memory.Release(); err != nil {
			return err
		}
		b.freed = true
	}
	return nil
}
