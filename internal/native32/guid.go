// SPDX-License-Identifier: MIT
package native32

import (
	"errors"
	"fmt"
)

type GUIDInvocation struct {
	NormalReturn bool
	HRESULT      uint32
	HRESULTKnown bool
	Cause        error
}

type GUIDFrame struct {
	storage *Allocation
	invoked bool
	result  GUIDInvocation
}

func NewGUIDFrame() (*GUIDFrame, error) {
	storage, err := NewAllocation(16)
	if storage == nil {
		return nil, err
	}
	return &GUIDFrame{storage: storage}, err
}

func (f *GUIDFrame) Invoke() GUIDInvocation {
	if f == nil {
		return GUIDInvocation{Cause: errors.New("native32 GUID lacks its frame")}
	}
	if f.invoked {
		return f.result
	}
	f.invoked = true
	if err := f.storage.checkedRange(0, 16); err != nil {
		f.result.Cause = err
		return f.result
	}
	n, err := fillGUID(f.storage.mapping)
	if err != nil {
		f.result.Cause = err
		return f.result
	}

	for i := 0; i < n; i++ {
		f.storage.known[i] = true
	}
	if n != 16 {
		f.result.Cause = fmt.Errorf("native32 GUID producer returned %d of 16 bytes", n)
		return f.result
	}

	f.storage.mapping[7] = (f.storage.mapping[7] & 0x0f) | 0x40
	f.storage.mapping[8] = (f.storage.mapping[8] & 0x3f) | 0x80
	f.result = GUIDInvocation{NormalReturn: true, HRESULT: 0, HRESULTKnown: true}
	return f.result
}

func (f *GUIDFrame) Read16LE(offset int) (uint16, error) {
	if f == nil {
		return 0, ErrReleased
	}
	return f.storage.Read16LE(offset)
}

func (f *GUIDFrame) Read32LE(offset int) (uint32, error) {
	if f == nil {
		return 0, ErrReleased
	}
	return f.storage.Read32LE(offset)
}

func (f *GUIDFrame) Address32(offset int) (uint32, error) {
	if f == nil {
		return 0, ErrReleased
	}
	return f.storage.Address32(offset)
}

func (f *GUIDFrame) Release() error {
	if f == nil {
		return nil
	}
	return f.storage.Release()
}
