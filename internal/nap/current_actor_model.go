// SPDX-License-Identifier: MIT
package nap

import "errors"

func (a *CurrentActor) UpdateModel(root int, at float32, controllers bool) error {
	if a != nil && a.terminal {
		return unsupportedCurrent("terminal Actor cannot execute UpdateModel")
	}
	if err := a.requirePhysicalKFMBody(); err != nil {
		return err
	}
	if a == nil || a.origin == nil || !a.origin.tree.valid(root) {
		return errors.New("CURRENT model update requires the bound actor and actual root")
	}
	tree := a.origin.tree
	seen := make(map[int]bool)
	var reaches func(int) (bool, error)
	reaches = func(id int) (bool, error) {
		if !tree.valid(id) || seen[id] {
			return false, errors.New("CURRENT model route has an invalid/repeated AV")
		}
		seen[id] = true
		if id == a.master {
			return true, nil
		}
		node := tree.nodes[id]
		if node.switchState != nil {
			selected := node.selectedChild()
			if selected < 0 {
				return false, nil
			}
			return reaches(selected)
		}
		for _, child := range node.children {
			if child >= 0 {
				found, err := reaches(child)
				if err != nil || found {
					return found, err
				}
			}
		}
		return false, nil
	}
	if controllers && a.currentActorManager.physical == nil {
		manager, err := reaches(root)
		if err != nil {
			return err
		}
		if manager {
			if err := a.Publish(float64(at)); err != nil {
				return err
			}
		}
	}
	return tree.Update(root, CurrentUpdate{Time: at, VisitHidden: true, Controllers: controllers})
}
