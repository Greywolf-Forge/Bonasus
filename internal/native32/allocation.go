// SPDX-License-Identifier: MIT

package native32

import (
	"encoding/binary"
	"errors"
	"fmt"
)

var (
	ErrReleased = errors.New("native32 allocation is not live")
	ErrUnknown  = errors.New("native32 read reached unknown source bytes")
)

type Allocation struct {
	mapping  []byte
	known    []bool
	base     uint64
	size     int
	live     bool
	admitted bool
}

func NewAllocation(size int) (*Allocation, error) {
	if size <= 0 || uint64(size) > uint64(^uint32(0)) {
		return nil, fmt.Errorf("native32 invalid allocation size %d", size)
	}
	mapping, err := mapMemory(size)
	if err != nil {
		return nil, err
	}
	a := &Allocation{mapping: mapping, size: size, live: true}
	a.base = mappingAddress(mapping)
	if len(mapping) != size || a.base == 0 || a.base > uint64(^uint32(0)) ||
		uint64(size-1) > uint64(^uint32(0))-a.base {
		failure := errors.New("native32 mapping does not fit its complete 32-bit source span")
		if err := a.Release(); err != nil {
			return a, errors.Join(failure, err)
		}
		return nil, failure
	}
	a.known = make([]bool, size)
	a.admitted = true
	return a, nil
}

func (a *Allocation) checkedRange(offset, size int) error {
	if a == nil || !a.live {
		return ErrReleased
	}
	if !a.admitted {
		return errors.New("native32 mapping construction remains unadmitted")
	}
	if offset < 0 || size < 0 || offset > a.size || size > a.size-offset {
		return fmt.Errorf("native32 range offset=%d size=%d allocation=%d", offset, size, a.size)
	}
	return nil
}

func (a *Allocation) Size() int {
	if a == nil {
		return 0
	}
	return a.size
}

func (a *Allocation) ReadAt(offset int, dst []byte) error {
	if err := a.checkedRange(offset, len(dst)); err != nil {
		return err
	}
	for i := range dst {
		if !a.known[offset+i] {
			return fmt.Errorf("%w at offset %d", ErrUnknown, offset+i)
		}
	}
	copy(dst, a.mapping[offset:offset+len(dst)])
	return nil
}

func (a *Allocation) WriteAt(offset int, src []byte) error {
	if err := a.checkedRange(offset, len(src)); err != nil {
		return err
	}
	copy(a.mapping[offset:offset+len(src)], src)
	for i := range src {
		a.known[offset+i] = true
	}
	return nil
}

func (a *Allocation) Read16LE(offset int) (uint16, error) {
	var b [2]byte
	if err := a.ReadAt(offset, b[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint16(b[:]), nil
}

func (a *Allocation) Read32LE(offset int) (uint32, error) {
	var b [4]byte
	if err := a.ReadAt(offset, b[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(b[:]), nil
}

func (a *Allocation) Address32(offset int) (uint32, error) {
	if err := a.checkedRange(offset, 1); err != nil {
		return 0, err
	}
	address := a.base + uint64(offset)
	if address > uint64(^uint32(0)) {
		return 0, errors.New("native32 reached address exceeds 32 bits")
	}
	return uint32(address), nil
}

func (a *Allocation) Release() error {
	if a == nil || !a.live {
		return nil
	}
	if err := unmapMemory(a.mapping); err != nil {
		return err
	}
	clear(a.known)
	a.mapping, a.known = nil, nil
	a.base, a.live, a.admitted = 0, false, false
	return nil
}
