// SPDX-License-Identifier: MIT
package nap

import "errors"

func (s *CurrentTree) HasCurrentNamedSkin(view CurrentView) (bool, error) {
	return s.hasCurrentPhysicalGeometryScope(view, "named Skin", func(node *plotCurrentAV) bool {
		return node.skin != nil && node.shader != nil
	})
}

func (s *CurrentTree) hasCurrentPhysicalGeometryScope(view CurrentView, role string, selected func(*plotCurrentAV) bool) (bool, error) {
	root, err := s.currentDrawRoot(view.Root)
	if err != nil || view.Import < 0 || view.Import >= len(s.imports) ||
		view.Space >= 0 && !s.valid(view.Space) {
		return false, errors.New("CURRENT " + role + " scope has an invalid view")
	}
	origin := s.imports[view.Import]
	if origin == nil || origin.tree != s {
		return false, errors.New("CURRENT " + role + " scope has no owning import")
	}
	if !origin.physicalSource {
		return false, nil
	}
	var contains func(int) (bool, error)
	contains = func(id int) (bool, error) {
		if !s.valid(id) {
			return false, errors.New("CURRENT " + role + " scope has an invalid child")
		}
		node := s.nodes[id]

		if !node.replaced && node.origin == origin && isShaderGeometry(node.record) && selected(node) {
			return true, nil
		}
		for _, child := range node.children {
			if child >= 0 {
				found, err := contains(child)
				if err != nil || found {
					return found, err
				}
			}
		}
		return false, nil
	}
	return contains(root)
}
