// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"strings"
)

type CurrentChildInsertRefusal struct {
	parent CurrentAVReference
	index  int
	phase  string
	carry  CurrentAVSlot
	output CurrentAVSlot
	cause  error
}

func (f *CurrentChildInsertRefusal) Error() string {
	return fmt.Sprintf("CURRENT child insertion at slot %d (%s): %v", f.index, f.phase, f.cause)
}
func (f *CurrentChildInsertRefusal) Unwrap() error              { return f.cause }
func (f *CurrentChildInsertRefusal) Phase() string              { return f.phase }
func (f *CurrentChildInsertRefusal) Index() int                 { return f.index }
func (f *CurrentChildInsertRefusal) Parent() CurrentAVReference { return f.parent }

func (f *CurrentChildInsertRefusal) Carry() CurrentAVReference     { return f.carry.Borrow() }
func (f *CurrentChildInsertRefusal) OldOutput() CurrentAVReference { return f.output.Borrow() }
func (f *CurrentChildInsertRefusal) CarryRetainPending() bool      { return f.carry.pendingRetain }

func (f *CurrentChildInsertRefusal) fail(err error) error {
	f.cause = err
	return f
}

func (s *CurrentTree) InsertChildFirst(parent int, incoming CurrentAVReference) error {
	return s.insertChild(parent, incoming, 0)
}

func (s *CurrentTree) InsertChildBeforeMarker(parent int, incoming CurrentAVReference, marker string) error {
	if marker == "" {
		return unsupportedCurrent("empty child insertion marker")
	}
	n, err := s.ChildSlotCount(parent)
	if err != nil {
		return err
	}
	for i := 0; i < n; i++ {
		child, err := s.Child(parent, i)
		if err != nil {
			return err
		}
		if child < 0 {
			continue
		}
		name, err := s.privateAVName(child)
		if err != nil {
			return err
		}
		if strings.EqualFold(name, marker) {
			return s.insertChild(parent, incoming, i)
		}
	}
	return s.InsertChildFirst(parent, incoming)
}

func (s *CurrentTree) insertChild(parent int, incoming CurrentAVReference, first int) error {
	if s == nil || !s.IsNode(parent) {
		return unsupportedCurrent("CURRENT child insertion requires its live NiNode parent")
	}
	if s.shadowMaterialPending != nil {
		return unsupportedCurrent("CURRENT child insertion must finish the pending Unit shadow material call")
	}
	ref, err := s.AVReference(parent)
	if err != nil {
		return err
	}
	if !currentPlainNodeBody(ref.node.record.Type) {
		return unsupportedCurrent("CURRENT child insertion requires its qualified plain NiNode dispatch")
	}
	state, err := currentAVLifetimeOf(ref.node)
	if err != nil {
		return err
	}
	if state.terminal {
		return unsupportedCurrent("CURRENT child insertion parent has a terminal prefix")
	}
	if !incoming.IsNull() {
		tree, object, err := incoming.Resolve()
		if err != nil {
			return err
		}
		if tree != s {
			return unsupportedCurrent("CURRENT child insertion incoming AV is in another namespace")
		}

		for ancestor := parent; ancestor >= 0; ancestor = s.nodes[ancestor].parent {
			if !s.valid(ancestor) {
				return unsupportedCurrent("CURRENT child insertion parent chain lacks its physical namespace")
			}
			if ancestor == object {
				return unsupportedCurrent("CURRENT child insertion attachment cycle")
			}
		}
	}
	f := &CurrentChildInsertRefusal{parent: ref, index: first, phase: "carry-retain"}
	f.carry.node = incoming.node
	if f.carry.node != nil {
		f.carry.pendingRetain = true
		if err := retainCurrentAV(f.carry.node); err != nil {
			return f.fail(err)
		}
		f.carry.pendingRetain = false
	}
	f.phase = "size"
	size, err := currentAVChildSlotCount(ref.node)
	if err != nil {
		return f.fail(err)
	}
	if cap(ref.node.children) < int(ref.node.childCapacity) {
		return f.fail(unsupportedCurrent("CURRENT child insertion lacks its physical child allocation"))
	}
	for f.index < size {
		f.phase = "SetAt"
		old, err := ref.SetChildAt(uint16(f.index), f.carry.Borrow())
		if err != nil {
			return f.fail(err)
		}
		f.output.node = old.node
		if f.carry.node != f.output.node {
			f.phase = "carry-release"
			if f.carry.node != nil {
				if err := releaseCurrentAV(f.carry.node); err != nil {
					return f.fail(err)
				}
			}

			f.phase = "carry-store-retain"
			f.carry.node = f.output.node
			if f.carry.node != nil {
				f.carry.pendingRetain = true
				if err := retainCurrentAV(f.carry.node); err != nil {
					return f.fail(err)
				}
				f.carry.pendingRetain = false
			}
		}
		f.phase = "output-release"
		if f.output.node != nil {
			if err := releaseCurrentAV(f.output.node); err != nil {
				return f.fail(err)
			}
		}
		f.output.node = nil
		f.phase = "size"
		size, err = currentAVChildSlotCount(ref.node)
		if err != nil {
			return f.fail(err)
		}
		f.index++
	}
	f.phase = "Attach(false)"

	if !f.carry.Borrow().IsNull() {
		tree, object, err := f.carry.Borrow().Resolve()
		if err != nil {
			return f.fail(err)
		}
		if tree != s {
			return f.fail(unsupportedCurrent("CURRENT child insertion carry left its physical namespace"))
		}
		if err := s.Attach(parent, object, false); err != nil {
			return f.fail(err)
		}
	}
	f.phase = "final-carry-release"
	if f.carry.node != nil {
		if err := releaseCurrentAV(f.carry.node); err != nil {
			return f.fail(err)
		}
	}
	f.carry.node = nil
	return nil
}
