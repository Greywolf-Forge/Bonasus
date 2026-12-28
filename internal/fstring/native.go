// SPDX-License-Identifier: MIT
package fstring

import "bonasusx5/internal/native32"

func NewNativeOwner() (*Owner, error) { return NewOwner(allocateNative) }

func allocateNative(size int) (Allocation, error) {
	memory, err := native32.NewAllocation(size)
	if memory == nil {
		return nil, err
	}
	return memory, err
}
