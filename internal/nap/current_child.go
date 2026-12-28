// SPDX-License-Identifier: MIT
package nap

import "errors"

func (s *CurrentTree) Child(object, slot int) (int, error) {
	if s == nil || !s.IsNode(object) || slot < 0 {
		return -1, errors.New("invalid CURRENT child-slot read")
	}
	if slot >= len(s.nodes[object].children) {
		return -1, nil
	}
	return s.nodes[object].children[slot], nil
}

func (s *CurrentTree) ChildSlotCount(object int) (int, error) {
	if s == nil || !s.IsNode(object) {
		return 0, errors.New("invalid CURRENT child-range read")
	}
	return currentAVChildSlotCount(s.nodes[object])
}

func currentAVChildSlotCount(node *plotCurrentAV) (int, error) {
	if !node.childStorageKnown || len(node.children) > int(node.childCapacity) {
		return 0, unsupportedCurrent("CURRENT child range lacks its physical WORD header")
	}
	return len(node.children), nil
}
