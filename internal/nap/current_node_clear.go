// SPDX-License-Identifier: MIT
package nap

import "errors"

func (s *CurrentTree) ClearNodeChildren(object int) error {
	if s != nil && s.shadowMaterialPending != nil {
		return unsupportedCurrent("CURRENT child clear must finish the pending Unit shadow material call")
	}
	node, err := s.mutableNodeChildren(object)
	if err != nil {
		return err
	}
	for index, child := range node.children {
		if child < 0 {
			continue
		}

		if child >= len(s.nodes) || s.nodes[child] == nil {
			return errors.New("CURRENT array clear lost its physical child")
		}
		if err := releaseCurrentAV(s.nodes[child]); err != nil {
			return err
		}
		node.children[index] = -1
	}
	node.children = node.children[:0]
	node.childCount = 0
	return nil
}

func (s *CurrentTree) SetNodeChildGrow(object int, grow uint16) error {
	node, err := s.mutableNodeChildren(object)
	if err != nil {
		return err
	}
	node.childGrow = grow
	return nil
}

func (s *CurrentTree) mutableNodeChildren(object int) (*plotCurrentAV, error) {
	if !s.valid(object) {
		return nil, errors.New("CURRENT array mutation has no live Node")
	}
	node := s.nodes[object]
	if node.effectSnapshot || node.effectLifetime == nil || node.effectLifetime.terminal ||
		node.record == nil || node.record.Type != "NiNode" {
		return nil, unsupportedCurrent("CURRENT array mutation requires its physical NiNode header")
	}
	if !node.childStorageKnown || len(node.children) > int(node.childCapacity) ||
		cap(node.children) < int(node.childCapacity) {
		return nil, unsupportedCurrent("CURRENT array mutation lacks its physical WORD extent/capacity")
	}
	return node, nil
}
