// SPDX-License-Identifier: MIT
package nap

func (s *CurrentTree) FindCurrentCameraReference(root int) (CurrentCameraReference, error) {
	if root == -1 {
		return CurrentCameraReference{}, nil
	}
	if s == nil || !s.valid(root) {
		return CurrentCameraReference{}, unsupportedCurrent("Camera search requires its physical root")
	}
	visiting := make(map[*plotCurrentAV]bool)
	var visit func(*plotCurrentAV) (CurrentCameraReference, error)
	visit = func(n *plotCurrentAV) (CurrentCameraReference, error) {
		tree, object, err := currentCameraSearchAV(n)
		if err != nil {
			return CurrentCameraReference{}, err
		}
		if n.record.Type == "NiCamera" {
			return tree.CameraReference(object)
		}
		if visiting[n] {
			return CurrentCameraReference{}, unsupportedCurrent("Camera search reached a physical AV cycle")
		}
		visiting[n] = true
		defer delete(visiting, n)
		properties := n.unitProperties
		if properties == nil || !properties.physical || properties.retired {
			return CurrentCameraReference{}, unsupportedCurrent("Camera search lacks its actual AV property list")
		}
		list := properties.local
		for cursor := 0; cursor < len(list); {
			property := list[cursor].physicalProperty()
			next := cursor + 1
			if property == nil || property.terminal || property.retired {
				return CurrentCameraReference{}, unsupportedCurrent("Camera search reached unavailable physical Property")
			}

			if err := currentCameraSearchControllers(property.controller); err != nil {
				return CurrentCameraReference{}, err
			}
			cursor = next
		}
		if err := currentCameraSearchControllers(n.controller); err != nil {
			return CurrentCameraReference{}, err
		}
		if !tree.IsNode(object) {
			return CurrentCameraReference{}, nil
		}
		effects, err := tree.currentNodeEffects(object)
		if err != nil {
			return CurrentCameraReference{}, err
		}
		for cursor := 0; cursor < len(effects); {
			effect := effects[cursor]
			next := cursor + 1
			found, err := visit(effect.node)
			if err != nil || !found.IsNull() {
				return found, err
			}
			cursor = next
		}
		size, err := currentAVChildSlotCount(n)
		if err != nil {
			return CurrentCameraReference{}, err
		}
		for slot := 0; slot < size; slot++ {
			child, err := currentAVChild(n, n.children[slot])
			if err != nil {
				return CurrentCameraReference{}, err
			}
			if child != nil {
				found, err := visit(child)
				if err != nil || !found.IsNull() {
					return found, err
				}
			}
			size, err = currentAVChildSlotCount(n)
			if err != nil {
				return CurrentCameraReference{}, err
			}
		}
		return CurrentCameraReference{}, nil
	}
	return visit(s.nodes[root])
}

func currentCameraSearchAV(n *plotCurrentAV) (*CurrentTree, int, error) {
	tree, object, err := (CurrentAVReference{node: n}).Resolve()
	if err != nil {
		return nil, -1, err
	}
	if tree.observation || n.effectLifetime == nil || n.effectLifetime.terminal || n.effectLifetime.retired {
		return nil, -1, unsupportedCurrent("Camera search reached an unavailable physical AV")
	}
	return tree, object, nil
}

func currentCameraSearchControllers(head *currentTimeController) error {
	seen := make(map[*currentTimeController]bool)
	for controller := head; controller != nil; controller = controller.next {

		if controller.life.kind == "" || controller.life.snapshot || controller.life.terminal || controller.life.retired {
			return unsupportedCurrent("Camera search reached unavailable physical Controller")
		}
		if seen[controller] {
			return unsupportedCurrent("Camera search reached a physical Controller cycle")
		}
		seen[controller] = true

	}
	return nil
}
