// SPDX-License-Identifier: MIT
package nap

func (s *CurrentTree) HasCurrentEnvironmentGeometry(view CurrentView) (bool, error) {
	return s.hasCurrentPhysicalGeometryScope(view, "rigid ENV", func(node *plotCurrentAV) bool {
		scope := node.environment
		return node.skin == nil && node.shader == nil && scope.known &&
			(scope.effect.node != nil || scope.effect.observation != nil)
	})
}
