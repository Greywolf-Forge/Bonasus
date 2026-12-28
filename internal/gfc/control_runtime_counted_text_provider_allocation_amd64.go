// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/native32"
)

var errCountedTextAllocation = errors.New("counted text provider requires its actual allocation reader")

type controlRuntimeRawConstructorWords struct {
	controlRuntimeCursorWords
	reads *native32.RawReader
}

func (w controlRuntimeRawConstructorWords) ReadConstructorWord(offset uint32) (uint32, error) {
	return w.reads.Read32LE(w.memory, int(offset))
}

func newControlRuntimeCountedTextProviderBirth(pool *controlRuntimeCountedWidePool) (*controlRuntimeCountedTextProviderBirth, error) {
	return allocateControlRuntimeCountedTextProviderBirth(pool, native32.NewAllocationWithRawReader)
}

func allocateControlRuntimeCountedTextProviderBirth(
	pool *controlRuntimeCountedWidePool,
	allocate func(int) (*native32.Allocation, *native32.RawReader, error),
) (*controlRuntimeCountedTextProviderBirth, error) {
	if allocate == nil {
		return nil, errCountedTextAllocation
	}
	memory, reads, err := allocate(0x5c)
	if memory == nil {
		if reads != nil {
			return nil, errors.Join(errCountedTextAllocation, err)
		}

		return nil, err
	}
	c := &controlRuntimeCountedTextProviderBirth{memory: memory, pool: pool, rawReads: reads}
	stop := func(cause error) (*controlRuntimeCountedTextProviderBirth, error) {

		c.entered, c.result = true, cause
		return c, cause
	}
	if err != nil {
		return stop(err)
	}
	if reads == nil {
		return stop(errCountedTextAllocation)
	}
	words := controlRuntimeCursorWords{memory: memory}
	for _, word := range [...][2]uint32{{8, 0x56471e89}, {12, 0x9fe1234a}} {
		if err := words.StoreConstructorWord(word[0], word[1]); err != nil {
			return stop(err)
		}
	}
	return c, c.Run()
}
