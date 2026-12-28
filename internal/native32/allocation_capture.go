// SPDX-License-Identifier: MIT
package native32

type CapturedBytes struct {
	data  []byte
	known []bool
}

func (a *Allocation) Capture(offset, size int) (CapturedBytes, error) {
	if err := a.checkedRange(offset, size); err != nil {
		return CapturedBytes{}, err
	}
	return CapturedBytes{
		data:  append([]byte(nil), a.mapping[offset:offset+size]...),
		known: append([]bool(nil), a.known[offset:offset+size]...),
	}, nil
}

func (a *Allocation) Restore(offset int, value CapturedBytes) error {
	if err := a.checkedRange(offset, len(value.data)); err != nil {
		return err
	}
	copy(a.mapping[offset:offset+len(value.data)], value.data)
	copy(a.known[offset:offset+len(value.known)], value.known)
	return nil
}
