// SPDX-License-Identifier: MIT
package nap

func (s *CurrentTree) HasCurrentSkinGeometry(view CurrentView) (bool, error) {
	return s.hasCurrentPhysicalGeometryScope(view, "Skin", func(node *plotCurrentAV) bool {
		return node.skin != nil
	})
}
