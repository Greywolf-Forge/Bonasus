// SPDX-License-Identifier: MIT
package nap

import "errors"

type CurrentPropertySlot struct{ slot currentPropertyPointerSlot }

func (s *CurrentPropertySlot) Borrow() CurrentPropertyReference {
	if s == nil {
		return CurrentPropertyReference{}
	}
	return CurrentPropertyReference{s.slot.ref}
}

func (s *CurrentPropertySlot) Set(ref CurrentPropertyReference) error {
	if s == nil {
		return errors.New("nil CURRENT property owner slot")
	}
	return s.slot.set(ref.ref)
}

func (s *CurrentPropertySlot) Clear() error { return s.Set(CurrentPropertyReference{}) }
