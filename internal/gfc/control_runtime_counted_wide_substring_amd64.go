// SPDX-License-Identifier: MIT
package gfc

import (
	"encoding/binary"
	"errors"
	"fmt"

	"bonasusx5/internal/native32"
)

type controlRuntimeCountedWideReset struct {
	pool       *controlRuntimeCountedWidePool
	slot       *controlRuntimeCountedWideCell
	old, empty *native32.Allocation
	entered    bool
	active     bool
	result     error
}

func (f *controlRuntimeCountedWideReset) Run() (result error) {
	if f == nil || f.active {
		return errControlCountedWide
	}
	if f.entered {
		return f.result
	}
	f.entered, f.active = true, true
	f.result = errors.New("counted-wide reset has not returned")
	defer func() {
		f.active = false
		if cause := recover(); cause != nil {
			f.result = fmt.Errorf("%w: reset interrupted: %v", errControlCountedWide, cause)
		}
		result = f.result
	}()
	f.result = f.reset()
	return f.result
}

func (f *controlRuntimeCountedWideReset) reset() error {
	oldPointer, err := f.slot.pointer()
	if err != nil {
		return err
	}
	emptyPointer, err := f.pool.emptyAddress()
	if err != nil {
		return err
	}
	f.empty = f.pool.empty
	if oldPointer == emptyPointer {
		return nil
	}
	f.old, err = f.slot.backingAt(oldPointer)
	if err != nil {
		return err
	}
	if err := f.pool.free(f.old); err != nil {
		return err
	}
	return f.slot.store(f.empty)
}

type controlRuntimeCountedWideSubstring struct {
	pool     *controlRuntimeCountedWidePool
	src, dst *controlRuntimeCountedWideCell
	start    uint32
	count    int32

	sourceLength, length, copyBytes, allocBytes uint32
	allocated                                   *native32.Allocation
	reset                                       *controlRuntimeCountedWideReset
	entered, active                             bool
	value                                       uint32
	result                                      error
}

func (f *controlRuntimeCountedWideSubstring) Run() (value uint32, result error) {
	if f == nil || f.active {
		return 0, errControlCountedWide
	}
	if f.entered {
		return f.value, f.result
	}
	f.entered, f.active = true, true
	f.result = errors.New("counted-wide substring has not returned")
	defer func() {
		f.active = false
		if cause := recover(); cause != nil {
			f.result = fmt.Errorf("%w: substring interrupted: %v", errControlCountedWide, cause)
		}
		value, result = f.value, f.result
	}()
	f.value, f.result = f.extract()
	return f.value, f.result
}

func (f *controlRuntimeCountedWideSubstring) extract() (uint32, error) {
	source, _, err := f.src.load()
	if err != nil {
		return 0, err
	}
	f.sourceLength, err = source.Read32LE(0)
	if err != nil {
		return 0, err
	}
	f.reset = &controlRuntimeCountedWideReset{pool: f.pool, slot: f.dst}
	if f.start > f.sourceLength || f.count == 0 {
		if err := f.reset.Run(); err != nil {
			return 0, err
		}
		return 0, nil
	}
	f.length = uint32(f.count)
	if f.count < 0 || f.start+f.length > f.sourceLength {
		f.length = f.sourceLength - f.start
	}
	if err := f.reset.Run(); err != nil {
		return 0, err
	}
	f.copyBytes = f.length * 2
	f.allocBytes = (f.copyBytes + 15) &^ uint32(7)
	f.allocated, err = f.pool.allocate(f.allocBytes)
	if err != nil {
		return 0, err
	}
	if f.allocated != nil {

		source, _, err = f.src.load()
		if err != nil {
			return 0, err
		}
		sourceOffset := f.start*2 + 4
		if err := f.allocated.CopyFrom(4, source, int(sourceOffset), int(f.copyBytes)); err != nil {
			return 0, err
		}
		if err := f.allocated.WriteAt(int(f.copyBytes+4), []byte{0, 0, 0, 0}); err != nil {
			return 0, err
		}
		var header [4]byte
		binary.LittleEndian.PutUint32(header[:], f.length)
		if err := f.allocated.WriteAt(0, header[:]); err != nil {
			return 0, err
		}
		if err := f.dst.store(f.allocated); err != nil {
			return 0, err
		}
	}

	output, _, err := f.dst.load()
	if err != nil {
		return 0, err
	}
	return output.Read32LE(0)
}
