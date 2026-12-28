// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

func (s *CurrentTree) FindEffectReferenceByName(root int, name string) (CurrentEffectReference, error) {
	seen := make(map[int]bool)
	for {
		links, err := s.currentNodeEffects(root)
		if err != nil {
			return CurrentEffectReference{}, err
		}
		if seen[root] {
			return CurrentEffectReference{}, fmt.Errorf("CURRENT effect-name lookup cycle at %d", root)
		}
		seen[root] = true
		if len(s.nodes[root].capturedLights) != 0 {
			return CurrentEffectReference{}, unsupportedCurrent("effect-name lookup reached captured lights without their physical names")
		}
		for _, ref := range links {
			if ref.observation != nil || ref.node == nil || ref.node.replaced || ref.node.record == nil {
				return CurrentEffectReference{}, errors.New("effect-name lookup reached no live named effect")
			}

			if ref.node.namePresent && ref.node.record.Name == name {
				if _, _, err := ref.Resolve(); err != nil {
					return CurrentEffectReference{}, err
				}
				return ref, nil
			}
		}
		childNode := -1
		for index := 0; index < len(s.nodes[root].children); index++ {
			child := s.nodes[root].children[index]
			if child == -1 {
				continue
			}
			if !s.valid(child) || s.nodes[child].replaced || s.nodes[child].record == nil {
				return CurrentEffectReference{}, errors.New("effect-name lookup reached an invalid child slot")
			}
			if s.IsNode(child) {
				childNode = child
				break
			}
		}
		if childNode < 0 {
			return CurrentEffectReference{}, nil
		}
		root = childNode
	}
}
