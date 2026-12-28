// SPDX-License-Identifier: MIT
package nap

func (s *CurrentTree) HasCurrentDefaultGeometry(view CurrentView) (bool, error) {
	return s.hasCurrentPhysicalGeometryScope(view, "default Geometry", func(node *plotCurrentAV) bool {
		return node.shader == nil
	})
}
