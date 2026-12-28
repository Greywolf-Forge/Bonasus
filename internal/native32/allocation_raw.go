// SPDX-License-Identifier: MIT
package native32

import (
	"encoding/binary"
	"errors"
)

var ErrRawOwner = errors.New("native32 raw reader does not belong to the expected allocation")

type RawReader struct {
	owner *Allocation
}

func NewAllocationWithRawReader(size int) (*Allocation, *RawReader, error) {
	owner, err := NewAllocation(size)
	if err != nil || owner == nil {
		return owner, nil, err
	}
	if err := owner.checkedRange(0, 0); err != nil {
		return owner, nil, err
	}
	return owner, &RawReader{owner: owner}, nil
}

func (r *RawReader) Read32LE(expectedOwner *Allocation, offset int) (uint32, error) {
	if r == nil || r.owner == nil || expectedOwner == nil || r.owner != expectedOwner {
		return 0, ErrRawOwner
	}
	if err := expectedOwner.checkedRange(offset, 4); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(expectedOwner.mapping[offset : offset+4]), nil
}
