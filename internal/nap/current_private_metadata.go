// SPDX-License-Identifier: MIT
package nap

import "strings"

func (s *CurrentTree) HidePrivateCutTrees(root int) error {
	if s == nil || !s.valid(root) {
		return unsupportedCurrent("private metadata requires its physical CURRENT root")
	}
	if err := (CurrentAVReference{node: s.nodes[root]}).live(); err != nil {
		return err
	}
	if s.IsNode(root) {
		for slot := 0; ; slot++ {

			count, err := s.ChildSlotCount(root)
			if err != nil {
				return err
			}
			if slot >= count {
				break
			}
			child, err := s.Child(root, slot)
			if err != nil {
				return err
			}
			if child >= 0 {
				if err := s.HidePrivateCutTrees(child); err != nil {
					return err
				}
			}
		}
	}

	for slot := 0; ; slot++ {

		count, err := s.ExtraDataSlotCount(root)
		if err != nil {
			return err
		}
		if slot >= count {
			return nil
		}
		extra, err := s.ExtraDataSlot(root, slot)
		if err != nil {
			return err
		}
		if extra == nil || extra.Type() != "NiStringExtraData" {
			continue
		}
		text, present, err := extra.PhysicalString()
		if err != nil {
			return err
		}
		if !present {

			return unsupportedCurrent("scene metadata has a null NiStringExtraData value")
		}
		if privateCutTreeText(text) {
			if err := s.Hide(root, true); err != nil {
				return err
			}
		}

	}
}

func (s *CurrentTree) privateAVName(id int) (string, error) {
	ref, err := s.AVReference(id)
	if err != nil {
		return "", err
	}
	if err = ref.live(); err != nil {
		return "", err
	}
	n := ref.node
	if n.record == nil {
		return "", unsupportedCurrent("missing private scene AV record")
	}
	if !n.namePresent {
		return "", nil
	}
	return n.record.Name, nil
}

func (s *CurrentTree) HidePrivateShadows(root int) error {
	var visit func(int, int) error
	visit = func(id, depth int) error {
		name, err := s.privateAVName(id)
		if err != nil {
			return err
		}
		if strings.Contains(strings.ToLower(name[:min(63, len(name))]), "shadow") {
			return s.Hide(id, true)
		}
		if depth == 32 || !s.IsNode(id) {
			return nil
		}
		count, err := s.ChildSlotCount(id)
		if err != nil {
			return err
		}
		for i := 0; i < count; i++ {
			child, err := s.Child(id, i)
			if err != nil {
				return err
			}
			if child >= 0 {
				if err := visit(child, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return visit(root, 0)
}
