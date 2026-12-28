// SPDX-License-Identifier: MIT
package gfc

import (
	"encoding/binary"
	"errors"
	"fmt"

	"bonasusx5/internal/fstring"
	"bonasusx5/internal/native32"
)

func (p *ffontProcess) requireCountedWideStorage() (*controlRuntimeCountedWidePool, error) {
	if p == nil || p.issuer == nil {
		return nil, errors.New("counted-wide storage has no actual process")
	}
	if p.countedWideEntered {
		if p.countedWidePool == nil && p.countedWideError == nil {
			return nil, errors.New("counted-wide storage initialization is already active")
		}
		return p.countedWidePool, p.countedWideError
	}
	p.countedWideEntered = true
	p.countedWidePool = &controlRuntimeCountedWidePool{
		allocate: func(n uint32) (*native32.Allocation, error) {
			return native32.NewAllocation(int(n))
		},
		free: (*native32.Allocation).Release,
	}

	p.countedWidePool.empty, p.countedWideError = native32.NewAllocation(8)
	if p.countedWideError == nil {
		p.countedWideError = p.countedWidePool.empty.WriteAt(0, []byte{0, 0, 0, 0, 0, 0, 0, 0})
	}
	return p.countedWidePool, p.countedWideError
}

type controlRuntimeCountedWideInput struct {
	pool        *controlRuntimeCountedWidePool
	dst         *controlRuntimeCountedWideCell
	input       *native32.Allocation
	inputOffset int
	count       int32

	length, copyBytes, allocBytes uint32
	allocated                     *native32.Allocation
	entered, active               bool
	result                        error
}

func (f *controlRuntimeCountedWideInput) Run() (result error) {
	if f == nil || f.active {
		return errControlCountedWide
	}
	if f.entered {
		return f.result
	}
	f.entered, f.active = true, true
	f.result = errors.New("counted-wide input construction has not returned")
	defer func() {
		f.active = false
		if cause := recover(); cause != nil {
			f.result = fmt.Errorf("%w: input construction interrupted: %v", errControlCountedWide, cause)
		}
		result = f.result
	}()
	f.result = f.construct()
	return f.result
}

func (f *controlRuntimeCountedWideInput) storeEmpty() error {
	if _, err := f.pool.emptyAddress(); err != nil {
		return err
	}
	return f.dst.store(f.pool.empty)
}

func (f *controlRuntimeCountedWideInput) construct() error {
	source, sourceOffset := f.input, f.inputOffset
	if source == nil {
		return f.storeEmpty()
	}
	if f.count > 0 {
		f.length = uint32(f.count)
	} else {

		units, err := fstring.BorrowWideData(source, sourceOffset).ReadCString()
		if err != nil {
			return err
		}
		f.length = uint32(len(units))
	}

	f.copyBytes = f.length * 2
	f.allocBytes = (f.copyBytes + 15) &^ uint32(7)
	if f.pool == nil || f.pool.allocate == nil {
		return errControlCountedWide
	}
	var err error
	f.allocated, err = f.pool.allocate(f.allocBytes)
	if err != nil {
		return err
	}

	if err := f.dst.store(f.allocated); err != nil {
		return err
	}
	if f.allocated == nil {
		return f.storeEmpty()
	}
	var header [4]byte
	binary.LittleEndian.PutUint32(header[:], f.length)
	if err := f.allocated.WriteAt(0, header[:]); err != nil {
		return err
	}
	copyTarget, _, err := f.dst.load()
	if err != nil {
		return err
	}
	if err := copyTarget.CopyFrom(4, source, sourceOffset, int(f.copyBytes)); err != nil {
		return err
	}
	terminalTarget, _, err := f.dst.load()
	if err != nil {
		return err
	}
	return terminalTarget.WriteAt(int(f.copyBytes+4), []byte{0, 0, 0, 0})
}
