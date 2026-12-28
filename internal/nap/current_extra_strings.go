// SPDX-License-Identifier: MIT
package nap

func (e *CurrentExtraData) stringsLifetime() (*currentExtraLifetime, error) {
	if e == nil || e.current == nil || e.current.terminal || e.current.retired || e.kind != "NiStringsExtraData" {
		return nil, unsupportedCurrent("StringsExtraData has no live physical receiver")
	}
	return e.current, nil
}

func (e *CurrentExtraData) stringsCount() (uint32, error) {
	state, err := e.stringsLifetime()
	if err != nil {
		return 0, err
	}
	return state.payloadCount, nil
}

func (e *CurrentExtraData) observeStringCell(a *currentRawCStringArray, index uint32) {
	if a == nil || a.freed || e.current.stringArray != a {
		return
	}
	value := func(p *currentRawCString) string {
		if p == nil || p.freed {
			return ""
		}
		return shaderCString(string(p.known))
	}
	for uint32(len(e.value.Strings)) < a.initialized {
		e.value.Strings = append(e.value.Strings, value(a.cells[uint32(len(e.value.Strings))]))
	}
	if index < uint32(len(e.value.Strings)) {
		if p, known := a.cells[index]; known {
			e.value.Strings[index] = value(p)
		}
	}
	e.current.stringCellsInitialized = a.initialized
}

func (f *nifFields) stringsExtra(e *CurrentExtraData, wire *NIFExtraData) {
	n := f.word()
	if f.err != nil {
		return
	}
	if e == nil {
		if !f.fits(uint64(n), 4) {
			return
		}
		for j := uint32(0); j < n && f.err == nil; j++ {
			wire.Strings = append(wire.Strings, f.extraString(false, nil))
		}
		return
	}
	state := e.current
	state.payloadCount = n
	if n == 0 {
		state.stringArray = nil
		e.value.Strings = nil
		state.payloadPresent, state.stringCellsInitialized = false, 0
		return
	}
	state.stringArray = newCurrentRawCStringArray(n)
	e.value.Strings = nil
	state.payloadPresent, state.stringCellsInitialized = true, 0
	for j := uint32(0); f.err == nil; j++ {
		var count uint32
		count, f.err = e.stringsCount()
		if f.err != nil || j >= count {
			break
		}
		cell := currentRawCStringCell{array: e.current.stringArray, index: j}
		if f.err = cell.write(nil); f.err != nil {
			break
		}
		e.observeStringCell(cell.array, j)

		cell = currentRawCStringCell{array: e.current.stringArray, index: j}
		text := f.rawCStringAt(cell, func(bool) { e.observeStringCell(cell.array, j) })
		wire.Strings = append(wire.Strings, text)
	}
}

func (e *CurrentExtraData) copyStrings(source *CurrentExtraData) error {
	sourceState, err := source.stringsLifetime()
	if err != nil {
		return err
	}
	empty := sourceState.stringArray == nil || sourceState.payloadCount == 0
	state, err := e.stringsLifetime()
	if err != nil {
		return err
	}
	if empty {
		state.stringArray = nil
		state.payloadCount = 0
		state.payloadPresent, state.stringCellsInitialized = false, 0
		e.value.Strings = nil
		return nil
	}
	state.payloadCount = source.current.payloadCount
	state.stringArray = newCurrentRawCStringArray(source.current.payloadCount)
	state.payloadPresent, state.stringCellsInitialized = true, 0
	e.value.Strings = nil
	for j := uint32(0); ; j++ {
		count, err := source.stringsCount()
		if err != nil {
			return err
		}
		if j >= count {
			return nil
		}
		input, err := source.current.stringArray.read(j)
		if err != nil {
			return err
		}
		if input == nil {
			if err := e.current.stringArray.write(j, nil); err != nil {
				return err
			}
			e.observeStringCell(e.current.stringArray, j)
			continue
		}
		n, err := input.strlen()
		if err != nil {
			return err
		}
		capacity := n + 1
		allocated := newCurrentRawCString(capacity)
		if err := e.current.stringArray.write(j, allocated); err != nil {
			return err
		}
		e.observeStringCell(e.current.stringArray, j)

		input, err = source.current.stringArray.read(j)
		if err != nil {
			return err
		}
		destination, err := e.current.stringArray.read(j)
		if err != nil {
			return err
		}
		if err := copyCurrentRawCStringBounded(destination, capacity, input); err != nil {
			return err
		}
		e.observeStringCell(e.current.stringArray, j)
	}
}

func (s *currentSourceStream) saveStringsExtra(e *CurrentExtraData) error {
	count, err := e.stringsCount()
	if err != nil {
		return err
	}
	if err := s.saveU32(count); err != nil {
		return err
	}
	for j := uint32(0); ; j++ {
		count, err := e.stringsCount()
		if err != nil {
			return err
		}
		if j >= count {
			return nil
		}
		cell, err := e.current.stringArray.read(j)
		if err != nil {
			return err
		}
		if err := s.saveRawCString(cell); err != nil {
			return err
		}
	}
}
