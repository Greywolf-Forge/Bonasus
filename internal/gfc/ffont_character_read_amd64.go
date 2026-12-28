// SPDX-License-Identifier: MIT
package gfc

import (
	"encoding/binary"

	"bonasusx5/internal/fstring"
)

func sameFFontCharacterPointer(a, b fstring.WideData) (bool, error) {
	if a.IsNull() || b.IsNull() {
		return a.IsNull() && b.IsNull(), nil
	}
	x, err := a.Address32()
	if err != nil {
		return false, err
	}
	y, err := b.Address32()
	return x == y, err
}

func readFFontCharacter(data fstring.WideData, index uint32) (uint16, error) {
	var word [2]byte
	if err := data.ReadAt(int(uint64(index)*2), word[:]); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint16(word[:]), nil
}

func ffontCharacterLength(data fstring.WideData) (uint32, error) {
	for n := uint32(0); ; n++ {
		unit, err := readFFontCharacter(data, n)
		if err != nil {
			return n, err
		}
		if unit == 0 {
			return n, nil
		}
	}
}

type ffontMetricCharacters struct {
	count uint32
	read  func(uint32) (uint16, error)
}

func rawFFontMetricCharacters(data fstring.WideData, count uint32) ffontMetricCharacters {
	return ffontMetricCharacters{count: count, read: func(index uint32) (uint16, error) {
		return readFFontCharacter(data, index)
	}}
}

func denseFFontMetricCharacters(units []uint16) ffontMetricCharacters {
	units = ffontTerminatedSpan(units)
	return ffontMetricCharacters{count: uint32(len(units)), read: func(index uint32) (uint16, error) {
		return units[index], nil
	}}
}
