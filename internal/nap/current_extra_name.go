// SPDX-License-Identifier: MIT
package nap

func (f *nifFields) rawCString(dst **currentRawCString, observe func(bool)) string {
	return f.rawCStringAt(currentRawCStringPointer{slot: dst}, observe)
}

func (f *nifFields) rawCStringAt(dst currentRawCStringLocation, observe func(bool)) string {
	n := int32(f.word())
	if f.err != nil {
		return ""
	}
	if dst == nil {
		f.err = unsupportedCurrent("SOURCE raw CString has no physical pointer location")
		return ""
	}
	if n <= 0 {
		f.err = dst.write(nil)
		if f.err == nil && observe != nil {
			observe(false)
		}
		return ""
	}
	allocated := newCurrentRawCString(uint32(n) + 1)
	f.err = dst.write(allocated)
	if f.err != nil {
		return ""
	}
	if observe != nil {
		observe(true)
	}
	raw := f.sourceBytes(uint64(n), func(value []byte) error {
		err := allocated.writePrefix(value)
		if observe != nil {
			observe(true)
		}
		return err
	})
	if f.err == nil {

		var fresh *currentRawCString
		fresh, f.err = dst.read()
		if f.err == nil {
			f.err = fresh.storeNUL(uint32(n))
		}
		if f.err == nil && observe != nil {
			observe(false)
		}
	}
	return string(raw)
}

func (e *CurrentExtraData) observeRawName(pending bool) {
	p := e.current.rawName
	value := ""
	if p != nil && !p.freed {
		value = shaderCString(string(p.known))
	}
	e.name, e.value.Name = value, value
	e.current.namePresent, e.current.namePending = p != nil, pending
}

func (e *CurrentExtraData) setRawName(src *currentRawCString) error {
	if e == nil || e.current == nil || e.current.terminal || e.current.retired {
		return unsupportedCurrent("CURRENT ExtraData name setter has no live receiver")
	}
	err := setCurrentRawCString(&e.current.rawName, src)
	e.observeRawName(err != nil)
	return err
}

func (f *nifFields) extraName(e *CurrentExtraData) string {
	if e == nil {
		return f.extraString(false, nil)
	}
	return f.rawCString(&e.current.rawName, e.observeRawName)
}

func (e *CurrentExtraData) generatedRawName(value string) error {
	capacity := uint32(len(value)) + 1
	temporary := newCurrentRawCString(capacity)
	if err := temporary.writePrefix([]byte(value)); err != nil {
		return err
	}
	if err := temporary.storeNUL(capacity - 1); err != nil {
		return err
	}
	if err := e.setRawName(temporary); err != nil {
		return err
	}
	return temporary.release()
}
