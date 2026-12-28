// SPDX-License-Identifier: MIT
package session

import (
	"container/list"
	"errors"
	"unsafe"

	"bonasusx5/internal/presentation"
)

type engineSelectionEntity interface {
	engineSelectionFields() *presentation.UnitEntityFields
}

type unitSelectionKey struct {
	holder unsafe.Pointer
	serial uint64
	entity engineSelectionEntity
}

func (key unitSelectionKey) validate() error {
	if key.entity != nil {
		if key.holder != nil || key.serial != 0 || key.entity.engineSelectionFields() == nil {
			return errors.New("Engine selection has an invalid typed Entity identity")
		}
		return nil
	}
	if key.holder == nil || key.serial == 0 {
		return errors.New("Engine selection lacks an actual Entity identity")
	}
	return nil
}

func (key unitSelectionKey) sameAllocation(other unitSelectionKey) bool {
	if key.entity == nil {
		return other.entity == nil && key.holder == other.holder
	}
	return other.entity != nil && key.entity.engineSelectionFields() == other.entity.engineSelectionFields()
}

type unitSelectionList struct{ entries list.List }

func (s *unitSelectionList) qualify(key unitSelectionKey) error {
	if err := key.validate(); err != nil {
		return err
	}
	for node := s.entries.Front(); node != nil; node = node.Next() {
		existing := node.Value.(unitSelectionKey)
		if key.entity == nil && existing.entity == nil && existing.holder == key.holder && existing.serial != key.serial {
			return errors.New("Engine selection reached a reused Entity allocation")
		}
	}
	return nil
}
func (s *unitSelectionList) find(key unitSelectionKey) *list.Element {
	return findEngineSelection(s.entries.Front(), key)
}
func findEngineSelection(first *list.Element, key unitSelectionKey) *list.Element {
	for node := first; node != nil; node = node.Next() {
		if node.Value.(unitSelectionKey).sameAllocation(key) {
			return node
		}
	}
	return nil
}
func (s *unitSelectionList) insert(key unitSelectionKey, read func(unitSelectionKey) (bool, error), set func(unitSelectionKey, bool) error) (int32, error) {
	if err := s.qualify(key); err != nil {
		return 0, err
	}
	selected, err := read(key)
	if err != nil {
		return 0, err
	}

	if selected && s.find(key) != nil {
		return 3, nil
	}
	if err = set(key, true); err != nil {
		return 0, err
	}
	s.entries.PushBack(key)
	return 0, nil
}
func (s *unitSelectionList) remove(key unitSelectionKey, read func(unitSelectionKey) (bool, error), set func(unitSelectionKey, bool) error) (int32, error) {
	if err := s.qualify(key); err != nil {
		return 0, err
	}
	first := s.entries.Front()
	selected, err := read(key)
	if err != nil {
		return 0, err
	}
	if !selected {
		return 4, nil
	}
	node := findEngineSelection(first, key)
	if node == nil {
		return 4, nil
	}
	if err = set(key, false); err != nil {
		return 0, err
	}
	s.entries.Remove(node)
	return 0, nil
}
func (s *unitSelectionList) clear(set func(unitSelectionKey, bool) error) error {
	for node := s.entries.Front(); node != nil; {
		next := node.Next()
		if err := set(node.Value.(unitSelectionKey), false); err != nil {
			return err
		}
		node = next
	}
	s.entries.Init()
	return nil
}

func unitSetSelected(fields *presentation.UnitEntityFields, requested bool,
	timeZero func() error, notify func(int32) error, flag func(bool) error) error {
	if fields == nil {
		return errors.New("Unit selection lacks its actual Entity fields")
	}
	if (fields.Flags&0x80 != 0) == requested {
		return nil
	}
	mission := int32(46)
	if requested {
		if err := timeZero(); err != nil {
			return err
		}
		mission = 45
	}
	if err := notify(mission); err != nil {
		return err
	}
	if err := flag(requested); err != nil {
		return err
	}
	unitSelectedLeaf(fields, requested)
	return nil
}

func unitSelectedLeaf(fields *presentation.UnitEntityFields, selected bool) {
	if selected {
		fields.Flags |= 0x80
	} else {
		fields.Flags &^= 0x80
	}
}

func unitRetireSelection(fields *presentation.UnitEntityFields, enginePresent, done bool, unregister, withdraw, detach func() error) error {
	if fields.Descriptor == nil {
		return nil
	}
	if enginePresent && !done {
		if err := unregister(); err != nil {
			return err
		}
		if fields.Flags&0x80 != 0 {
			if err := withdraw(); err != nil {
				return err
			}
		}
		if err := detach(); err != nil {
			return err
		}
	}
	fields.Descriptor = nil
	return nil
}
