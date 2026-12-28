// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

func initializeCurrentAVChildren(node *plotCurrentAV, capacity int, grow uint16) error {
	if node == nil || node.effectLifetime == nil || node.effectLifetime.references != 0 ||
		node.childStorageKnown || len(node.children) != 0 {
		return errors.New("CURRENT child constructor requires a literal fresh AV")
	}
	node.childStorageKnown, node.childGrow = true, grow
	node.childCapacity, node.childCount = 0, 0
	node.children = nil
	return reserveCurrentAVChildren(node, capacity)
}

func currentAVChild(node *plotCurrentAV, object int) (*plotCurrentAV, error) {
	if object < 0 {
		return nil, nil
	}
	tree := currentAVNamespace(node)
	if tree == nil || !tree.valid(object) {
		return nil, errors.New("CURRENT child array has no live physical namespace")
	}
	return tree.nodes[object], nil
}

func reserveCurrentAVChildren(node *plotCurrentAV, capacity int) error {
	if node == nil || !node.childStorageKnown || capacity < 0 || capacity > math.MaxUint16 ||
		len(node.children) > int(node.childCapacity) || cap(node.children) < int(node.childCapacity) {
		return errors.New("CURRENT child reserve lacks a qualified WORD array")
	}
	if capacity == int(node.childCapacity) {
		return nil
	}
	if capacity < len(node.children) {
		for index := capacity; index < len(node.children); index++ {
			child, err := currentAVChild(node, node.children[index])
			if err != nil {
				return err
			}
			if child != nil {
				if err := releaseCurrentAV(child); err != nil {
					return err
				}
				node.children[index] = -1
				node.childCount--
			}
		}
		node.children = node.children[:capacity]
	}
	old := node.children[:node.childCapacity]
	size := len(node.children)
	node.childCapacity = uint16(capacity)
	if capacity == 0 {
		node.children = nil
	} else {
		allocation := make([]int, capacity)
		for index := range allocation {
			allocation[index] = -1
		}
		node.children = allocation[:size]
		for index := 0; index < size; index++ {
			child, err := currentAVChild(node, old[index])
			if err != nil {
				return err
			}
			node.children[index] = old[index]
			if child != nil {
				if err := retainCurrentAV(child); err != nil {
					return err
				}
			}
		}
	}
	for index := len(old) - 1; index >= 0; index-- {
		child, err := currentAVChild(node, old[index])
		if err != nil {
			return err
		}
		if child != nil {
			if err := releaseCurrentAV(child); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *CurrentTree) setCurrentAVChildAt(parent, slot int, incoming CurrentAVReference) (CurrentAVReference, error) {
	if !s.valid(parent) || slot < 0 || slot >= math.MaxUint16 {
		return CurrentAVReference{}, errors.New("invalid CURRENT SetAt child slot")
	}
	node := s.nodes[parent]
	node.setCurrentSwitchSlot(slot)
	if !node.childStorageKnown || len(node.children) > int(node.childCapacity) {
		return CurrentAVReference{}, errors.New("CURRENT SetAt lacks the actual child array")
	}
	var next *plotCurrentAV
	nextObject := -1
	if !incoming.IsNull() {
		tree, object, err := incoming.Resolve()
		if err != nil {
			return CurrentAVReference{}, err
		}
		if tree != s {
			return CurrentAVReference{}, errors.New("CURRENT SetAt incoming AV is in another namespace")
		}
		next, nextObject = incoming.node, object
	}
	var old *plotCurrentAV
	if slot < len(node.children) {
		var err error
		old, err = currentAVChild(node, node.children[slot])
		if err != nil {
			return CurrentAVReference{}, err
		}
		if old != nil {
			if err := retainCurrentAV(old); err != nil {
				return CurrentAVReference{}, err
			}
			old.parent = -1
		}
	}

	if next != nil {
		if next.parent >= 0 {
			if err := s.Detach(nextObject); err != nil {
				return CurrentAVReference{}, err
			}
		}
		next.parent = parent
		if err := retainCurrentAV(next); err != nil {
			return CurrentAVReference{}, err
		}
	}
	if slot >= int(node.childCapacity) {
		if err := reserveCurrentAVChildren(node, slot+int(node.childGrow)); err != nil {
			return CurrentAVReference{}, err
		}
	}
	if err := s.storeCurrentAVChild(node, slot, nextObject, next, false); err != nil {
		return CurrentAVReference{}, err
	}
	if next != nil {
		if err := releaseCurrentAV(next); err != nil {
			return CurrentAVReference{}, err
		}
	}

	if old != nil {
		if err := retainCurrentAV(old); err != nil {
			return CurrentAVReference{}, err
		}
		if err := releaseCurrentAV(old); err != nil {
			return CurrentAVReference{}, err
		}
	}
	return CurrentAVReference{node: old}, nil
}

func (s *CurrentTree) storeCurrentAVChild(node *plotCurrentAV, slot, nextObject int, next *plotCurrentAV, holeCountAfter bool) error {
	if slot >= int(node.childCapacity) {
		return nil
	}
	if holeCountAfter {
		if slot >= len(node.children) || node.children[slot] >= 0 || next == nil {
			return errors.New("CURRENT Add reaches no physical NULL hole")
		}
	} else if slot >= len(node.children) {

		node.children = node.children[:slot+1]
		if next != nil {
			node.childCount++
		}
	} else if next != nil && node.children[slot] < 0 {
		node.childCount++
	} else if next == nil && node.children[slot] >= 0 {
		node.childCount--
	}
	previous, err := currentAVChild(node, node.children[slot])
	if err != nil {
		return err
	}
	if previous != next {
		if previous != nil {
			if err := releaseCurrentAV(previous); err != nil {
				return err
			}
		}
		node.children[slot] = nextObject
		if next != nil {
			if err := retainCurrentAV(next); err != nil {
				return err
			}
		}
	}
	if holeCountAfter {
		node.childCount++
	}
	return nil
}

func (s *CurrentTree) attachCurrentAVChild(parent, child int, firstFree bool) error {
	node, next := s.nodes[parent], s.nodes[child]
	if !node.childStorageKnown || len(node.children) > int(node.childCapacity) {
		return errors.New("CURRENT Attach lacks its physical child header")
	}
	if err := retainCurrentAV(next); err != nil {
		return err
	}
	if err := s.Detach(child); err != nil {
		return err
	}
	next.parent = parent
	if err := retainCurrentAV(next); err != nil {
		return err
	}
	slot, hole := len(node.children), false
	if firstFree {
		for index, object := range node.children {
			if object < 0 {
				slot, hole = index, true
				break
			}
		}
	}
	if !hole && slot >= int(node.childCapacity) {
		if err := reserveCurrentAVChildren(node, slot+int(node.childGrow)); err != nil {
			return err
		}
	}
	if err := s.storeCurrentAVChild(node, slot, child, next, hole); err != nil {
		return err
	}
	node.attachedSlot(slot)
	if err := releaseCurrentAV(next); err != nil {
		return err
	}
	return releaseCurrentAV(next)
}
