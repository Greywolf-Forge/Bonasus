// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"slices"
)

type CurrentPropertyReference struct{ ref currentUnitPropertyRef }

func (r CurrentPropertyReference) IsNull() bool { return r.ref.physicalProperty() == nil }

func (s *CurrentTree) LocalPropertyReference(object int, kind string) (CurrentPropertyReference, bool, error) {
	if s == nil || !s.valid(object) {
		return CurrentPropertyReference{}, false, errors.New("local property has no AV receiver")
	}
	state, err := s.nodes[object].unitLocalProperties()
	if err != nil {
		return CurrentPropertyReference{}, false, err
	}
	at, ref, err := state.first(kind)
	if err != nil || at < 0 {
		return CurrentPropertyReference{}, false, err
	}
	if !state.physical || ref.physicalProperty() == nil || ref.physicalProperty().terminal {
		return CurrentPropertyReference{}, false, unsupportedCurrent("local property is not a live physical owner")
	}
	return CurrentPropertyReference{ref}, true, nil
}

func (s *CurrentTree) mutablePropertyList(object int) (*currentUnitProperties, error) {
	if s == nil || !s.valid(object) {
		return nil, errors.New("property mutation has no AV receiver")
	}
	if s.shadowMaterialPending != nil {
		return nil, unsupportedCurrent("property mutation must finish the pending Unit shadow material call")
	}
	n := s.nodes[object]
	if n.effectSnapshot || n.effectLifetime == nil || n.effectLifetime.terminal {
		return nil, unsupportedCurrent("property mutation requires a live physical AV")
	}
	state, err := n.unitLocalProperties()
	if err != nil {
		return nil, err
	}
	if !state.physical || state.retired {
		return nil, unsupportedCurrent("property mutation requires its physical list")
	}
	if state.copyPending != nil {
		return nil, unsupportedCurrent("property mutation must finish the pending copy")
	}
	return state, nil
}

func (s *CurrentTree) AttachPropertyReference(object int, ref CurrentPropertyReference) error {
	state, err := s.mutablePropertyList(object)
	if err != nil {
		return err
	}
	return state.beginPropertyMutation(ref.ref, true)
}

func (s *CurrentTree) RemovePropertyReference(object int, ref CurrentPropertyReference) error {
	state, err := s.mutablePropertyList(object)
	if err != nil {
		return err
	}
	return state.beginPropertyMutation(ref.ref, false)
}

func (s *CurrentTree) RemoveFirstLocalProperty(object int, kind string) error {
	state, err := s.mutablePropertyList(object)
	if err != nil {
		return err
	}
	if state.mutation != nil {
		return unsupportedCurrent("property list has an unfinished mutation")
	}
	at, ref, err := state.first(kind)
	if err != nil || at < 0 {
		return err
	}
	return state.beginPropertyMutation(ref, false)
}

type currentPropertyListMutation struct {
	ref            currentUnitPropertyRef
	prepend, found bool
	done           bool
	phase          uint8

	byType, scanDone bool
	targetType       uint32
	scanNext         int
	scanPhase        uint8
	scanRefusal      error
}

type CurrentPropertyListCleanupError struct {
	cause     error
	state     *currentUnitProperties
	operation *currentPropertyListMutation
}

func (e *CurrentPropertyListCleanupError) Error() string {
	return fmt.Sprintf("CURRENT property-list temporary cleanup pending: %v", e.cause)
}
func (e *CurrentPropertyListCleanupError) Unwrap() error { return e.cause }
func (e *CurrentPropertyListCleanupError) FinishCleanup() error {
	if e == nil || e.state == nil || e.operation == nil || e.operation.done {
		return nil
	}
	if e.state.mutation != e.operation {
		return unsupportedCurrent("property-list cleanup lost its exact pending operation")
	}
	return e.state.finishPropertyMutation()
}

func (s *currentUnitProperties) beginPropertyMutation(ref currentUnitPropertyRef, prepend bool) error {
	return s.beginPropertyMutationOwned(ref, prepend, nil, nil)
}

func (s *currentUnitProperties) beginPropertyMutationForCopy(ref currentUnitPropertyRef, copy *currentPropertyListCopy) error {
	return s.beginPropertyMutationOwned(ref, true, copy, nil)
}

func (s *currentUnitProperties) beginPropertyMutationForShadow(ref currentUnitPropertyRef, prepend bool, shadow *currentUnitShadowMaterial) error {
	return s.beginPropertyMutationOwned(ref, prepend, nil, shadow)
}

func (s *currentUnitProperties) beginPropertyMutationOwned(ref currentUnitPropertyRef, prepend bool, copy *currentPropertyListCopy, shadow *currentUnitShadowMaterial) error {
	if s == nil || !s.physical || s.retired {
		return unsupportedCurrent("property-list mutation lacks physical storage")
	}
	if s.mutation != nil {
		return unsupportedCurrent("property list must finish its pending temporary")
	}
	if s.copyPending != copy || copy != nil && copy.target != s {
		return unsupportedCurrent("property list must finish its pending copy")
	}
	if s.shadowPending != shadow || shadow != nil && (shadow.state != s || shadow.done || shadow.tree == nil || shadow.tree.shadowMaterialPending != shadow) {
		return unsupportedCurrent("property list must finish its pending Unit shadow material call")
	}
	p := ref.physicalProperty()
	if p == nil && (ref.generated != nil || ref.origin != nil || ref.observation != nil || ref.texturingPointer != nil) {
		return unsupportedCurrent("property mutation cannot adopt an immutable or unqualified pointer")
	}
	if p != nil && p.terminal {
		return unsupportedCurrent("property mutation cannot retain a terminal pointer")
	}
	s.mutation = &currentPropertyListMutation{ref: ref, prepend: prepend}
	if err := s.finishPropertyMutation(); err != nil {
		if copy != nil {
			return err
		}
		return &CurrentPropertyListCleanupError{cause: err, state: s, operation: s.mutation}
	}
	return nil
}

func (s *currentUnitProperties) finishPropertyMutation() error {
	if s == nil || s.mutation == nil {
		return nil
	}
	op := s.mutation
	if op.byType && !op.scanDone {
		if err := s.finishPropertyTypeScan(); err != nil {
			return err
		}
		if op.done {
			return nil
		}
	}
	p := op.ref.physicalProperty()
	retain := func() error {
		if p == nil {
			return nil
		}
		return retainCurrentProperty(p)
	}
	release := func() error {
		if p == nil {
			return nil
		}
		return releaseCurrentProperty(p)
	}
	if op.prepend {
		for op.phase < 4 {
			var err error
			switch op.phase {
			case 0:
				err = retain()
			case 1:
				err = retain()
			case 2:
				s.local = slices.Insert(s.local, 0, op.ref)
			case 3:
				err = release()
			}
			if err != nil {
				return err
			}
			op.phase++
		}
		op.done = true
		s.mutation = nil
		return nil
	}
	end := uint8(11)
	if op.byType {
		end = 13
	}
	for op.phase < end {
		var err error
		switch op.phase {
		case 0:
			err = retain()
		case 1:
			for at, ref := range s.local {
				candidate := ref.physicalProperty()
				literalNull := candidate == nil && ref.origin == nil && ref.observation == nil && ref.texturingPointer == nil
				if (p != nil && candidate == p) || (p == nil && literalNull) {
					s.local = slices.Delete(s.local, at, at+1)
					op.found = true
					break
				}
			}
			if !op.found {
				op.phase = 7
				continue
			}
		case 2:
			err = retain()
		case 3:
			err = release()
		case 4:
			err = retain()
		case 5:
			err = release()
		case 6:

		case 7:
			err = retain()
		case 8:
			if op.found {
				err = release()
			}
		case 9:
			err = release()
		case 10:
			if op.byType {
				err = retain()
			} else {
				err = release()
			}
		case 11:
			err = release()
		case 12:
			err = release()
		}
		if err != nil {
			return err
		}
		op.phase++
	}
	op.done = true
	s.mutation = nil
	return nil
}
