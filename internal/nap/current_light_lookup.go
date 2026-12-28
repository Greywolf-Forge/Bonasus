// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

func (s *CurrentTree) FindCurrentLight(root int, kind DynamicEffectKind) (int, error) {
	ref, err := s.findCurrentLight(root, kind)
	if err != nil || ref.node == nil {
		return -1, err
	}
	object := s.localEffectObject(ref)
	if object < 0 {
		return -1, unsupportedCurrent("CURRENT light lookup found a foreign owner; use FindCurrentLightReference")
	}
	return object, nil
}

func (s *CurrentTree) FindCurrentLightReference(root int, kind DynamicEffectKind) (CurrentEffectReference, error) {
	ref, err := s.findCurrentLight(root, kind)
	if err != nil || ref.node == nil {
		return CurrentEffectReference{}, err
	}
	if _, _, err := ref.Resolve(); err != nil {
		return CurrentEffectReference{}, err
	}
	return ref, nil
}

func (s *CurrentTree) findCurrentLight(root int, kind DynamicEffectKind) (CurrentEffectReference, error) {
	switch kind {
	case DynamicAmbientLight, DynamicDirectionalLight, DynamicPointLight, DynamicSpotLight:
	default:
		return CurrentEffectReference{}, errors.New("CURRENT light lookup requires Light RTTI")
	}
	if root == -1 {
		return CurrentEffectReference{}, nil
	}
	if s == nil {
		return CurrentEffectReference{}, errors.New("CURRENT light lookup has no tree")
	}
	matches := func(actual DynamicEffectKind) bool {
		return actual == kind || kind == DynamicPointLight && actual == DynamicSpotLight
	}
	visiting := make(map[int]bool)
	var visit func(int) (CurrentEffectReference, error)
	visit = func(object int) (CurrentEffectReference, error) {
		if !s.valid(object) || s.nodes[object].record == nil || s.nodes[object].replaced {
			return CurrentEffectReference{}, fmt.Errorf("invalid CURRENT light lookup object %d", object)
		}
		if visiting[object] {
			return CurrentEffectReference{}, fmt.Errorf("CURRENT light lookup cycle at object %d", object)
		}
		node := s.nodes[object]
		if matches(DynamicEffectKind(node.record.Type)) {
			return CurrentEffectReference{node: node}, nil
		}
		if !s.IsNode(object) {
			return CurrentEffectReference{}, nil
		}
		visiting[object] = true
		defer delete(visiting, object)
		links, err := s.currentNodeEffects(object)
		if err != nil {
			return CurrentEffectReference{}, err
		}
		for _, ref := range links {
			actual, err := ref.kind()
			if err != nil {
				return CurrentEffectReference{}, err
			}
			if matches(actual) {
				return ref, nil
			}
		}
		for _, child := range node.children {
			if child == -1 {
				continue
			}
			found, err := visit(child)
			if err != nil || found.node != nil {
				return found, err
			}
		}
		return CurrentEffectReference{}, nil
	}
	return visit(root)
}
