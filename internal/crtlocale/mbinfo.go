// SPDX-License-Identifier: MIT
package crtlocale

import "bonasusx5/internal/native32"

const mbInfoBytes = 0x220

func (p *Process) allocateMBInfo() (*native32.Allocation, error) {
	a, err := p.allocate(mbInfoBytes, false)
	if a != nil {
		p.blocks[len(p.blocks)-1].mbInfo = true
	}
	return a, err
}

func (p *Process) mbInfoStorage(pointer uint32) (*native32.Allocation, error) {
	for i := len(p.blocks) - 1; i >= 0; i-- {
		b := p.blocks[i]
		if pointer == 0 || b.address != pointer {
			continue
		}
		if !b.mbInfo {
			return nil, ErrOtherPTDState
		}
		if b.freed {
			return nil, native32.ErrReleased
		}
		if _, err := b.memory.Address32(0); err != nil {
			return nil, err
		}
		return b.memory, nil
	}
	return nil, ErrOtherPTDState
}

func (p *Process) publishMBInfo(next *native32.Allocation) error {
	if err := p.check(); err != nil {
		return err
	}
	pointer, err := address(next)
	if err != nil {
		return err
	}
	if _, err = p.mbInfoStorage(pointer); err != nil {
		return err
	}
	return write32(p.mbCurrent, 0, pointer)
}

func (t *Thread) updateMBInfo() (selected uint32, err error) {
	if t == nil || t.process == nil {
		return 0, ErrUnbound
	}
	p := t.process
	p.mu.Lock()
	defer p.mu.Unlock()
	if err = t.check(); err != nil {
		return 0, err
	}
	defer func() { err = p.stop(err) }()
	slot, err := t.slot.Read32LE(0)
	if err != nil {
		return 0, err
	}
	expected, err := address(t.ptd)
	if err != nil {
		return 0, err
	}
	if slot != expected {
		return 0, ErrForeignAddress
	}
	old, err := t.ptd.Read32LE(0x60)
	if err != nil {
		return 0, err
	}
	current, err := p.mbCurrent.Read32LE(0)
	if err != nil {
		return 0, err
	}
	if old == current {
		if old != 0 {
			_, err = p.mbInfoStorage(old)
		}
		return old, err
	}
	if old != 0 {
		memory, err := p.mbInfoStorage(old)
		if err != nil {
			return 0, err
		}
		count, err := memory.Read32LE(0)
		if err != nil {
			return 0, err
		}
		count--
		if err = write32(memory, 0, count); err != nil {
			return 0, err
		}
		if count == 0 {
			if err = p.free(old); err != nil {
				return 0, err
			}
		}
	}

	current, err = p.mbCurrent.Read32LE(0)
	if err != nil {
		return 0, err
	}
	if err = write32(t.ptd, 0x60, current); err != nil {
		return 0, err
	}
	current, err = p.mbCurrent.Read32LE(0)
	if err != nil {
		return 0, err
	}
	memory, err := p.mbInfoStorage(current)
	if err != nil {
		return 0, err
	}
	count, err := memory.Read32LE(0)
	if err != nil {
		return 0, err
	}
	if err = write32(memory, 0, count+1); err != nil {
		return 0, err
	}
	return current, nil
}

func (t *Thread) releaseMBInfo() error {
	p := t.process
	pointer, err := t.ptd.Read32LE(0x60)
	if err != nil || pointer == 0 {
		return err
	}
	memory, err := p.mbInfoStorage(pointer)
	if err != nil {
		return err
	}
	count, err := memory.Read32LE(0)
	if err != nil {
		return err
	}
	count--
	if err = write32(memory, 0, count); err != nil || count != 0 {
		return err
	}
	current, err := p.mbCurrent.Read32LE(0)
	if err != nil {
		return err
	}
	if pointer != current {
		return p.free(pointer)
	}
	return nil
}
