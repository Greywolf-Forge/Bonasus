// SPDX-License-Identifier: MIT
package nap

type CurrentGeneratedPropertyCleanupError struct {
	cause     error
	refs      []CurrentPropertyReference
	slots     []*currentPropertyPointerSlot
	next      int
	innerDone bool
}

func (e *CurrentGeneratedPropertyCleanupError) Error() string {
	if e.cause == nil {
		return "generated property caller cleanup is pending"
	}
	return "generated property caller cleanup is pending: " + e.cause.Error()
}
func (e *CurrentGeneratedPropertyCleanupError) Unwrap() error { return e.cause }
func (e *CurrentGeneratedPropertyCleanupError) FinishCleanup() error {
	if e == nil {
		return nil
	}

	if !e.innerDone {
		if err := finishGlobeMapCleanupCause(e.cause); err != nil {
			return err
		}
		e.innerDone = true
	}
	for len(e.slots) != 0 {
		last := len(e.slots) - 1
		if err := e.slots[last].release(); err != nil {
			return err
		}
		e.slots = e.slots[:last]
	}
	for e.next < len(e.refs) {
		if err := deleteUnownedGeneratedProperty(e.refs[e.next]); err != nil {
			return err
		}
		e.next++
	}
	e.refs = nil
	return nil
}

func deleteUnownedGeneratedProperty(ref CurrentPropertyReference) error {
	p := ref.ref.physicalProperty()
	if p == nil || p.retired || p.references != 0 {
		return nil
	}
	return ref.DeleteUnowned()
}

func keepGeneratedPropertyLocals(cause error, properties ...*CurrentGeneratedProperty) error {
	if cause == nil {
		return nil
	}
	e := &CurrentGeneratedPropertyCleanupError{cause: cause}
	for index := len(properties) - 1; index >= 0; index-- {
		ref := properties[index]
		if ref == nil {
			continue
		}
		p := ref.ref.physicalProperty()
		if p != nil && !p.retired && p.references == 0 {
			e.refs = append(e.refs, *ref)
		}
	}
	if len(e.refs) == 0 {
		return cause
	}
	return e
}
