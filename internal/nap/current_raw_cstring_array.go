// SPDX-License-Identifier: MIT
package nap

type currentRawCStringLocation interface {
	read() (*currentRawCString, error)
	write(*currentRawCString) error
}

type currentRawCStringPointer struct{ slot **currentRawCString }

func (p currentRawCStringPointer) read() (*currentRawCString, error) {
	if p.slot == nil {
		return nil, unsupportedCurrent("raw CString has no physical pointer location")
	}
	return *p.slot, nil
}
func (p currentRawCStringPointer) write(value *currentRawCString) error {
	if p.slot == nil {
		return unsupportedCurrent("raw CString has no physical pointer location")
	}
	*p.slot = value
	return nil
}

type currentRawCStringArray struct {
	self        *currentRawCStringArray
	capacity    uint32
	cells       map[uint32]*currentRawCString
	initialized uint32
	freed       bool
}

func newCurrentRawCStringArray(count uint32) *currentRawCStringArray {
	a := &currentRawCStringArray{capacity: count * 4, cells: make(map[uint32]*currentRawCString)}
	a.self = a
	return a
}

func (a *currentRawCStringArray) live() error {
	if a == nil || a.self != a || a.freed {
		return unsupportedCurrent("StringsExtraData has no live physical pointer allocation")
	}
	return nil
}
func (a *currentRawCStringArray) cellSpan(index uint32) error {
	if err := a.live(); err != nil {
		return err
	}
	if uint64(index)*4+4 > uint64(a.capacity) {
		return unsupportedCurrent("StringsExtraData pointer cell %d is outside its allocated span", index)
	}
	return nil
}
func (a *currentRawCStringArray) read(index uint32) (*currentRawCString, error) {
	if err := a.cellSpan(index); err != nil {
		return nil, err
	}
	value, known := a.cells[index]
	if !known {
		return nil, unsupportedCurrent("CURRENT StringsExtraData reached an uninitialized pointer cell %d", index)
	}
	return value, nil
}
func (a *currentRawCStringArray) write(index uint32, value *currentRawCString) error {
	if err := a.cellSpan(index); err != nil {
		return err
	}
	a.cells[index] = value
	for uint64(a.initialized)*4+4 <= uint64(a.capacity) {
		if _, known := a.cells[a.initialized]; !known {
			break
		}
		a.initialized++
	}
	return nil
}
func (a *currentRawCStringArray) release() error {
	if a == nil {
		return nil
	}
	if err := a.live(); err != nil {
		return err
	}
	a.freed, a.cells = true, nil
	return nil
}

type currentRawCStringCell struct {
	array *currentRawCStringArray
	index uint32
}

func (p currentRawCStringCell) read() (*currentRawCString, error) {
	return p.array.read(p.index)
}
func (p currentRawCStringCell) write(value *currentRawCString) error {
	return p.array.write(p.index, value)
}
