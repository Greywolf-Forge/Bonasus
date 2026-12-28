// SPDX-License-Identifier: MIT
package nap

import "errors"

func (s *CurrentTree) InstanceWithSkinCPUObject(view CurrentView, object int, profile *SkinCPUProjection) (*Pose, error) {
	if profile == nil || !profile.ready {
		return nil, errors.New("software Skin view requires its initialized renderer profile")
	}
	root, err := s.currentDrawRoot(view.Root)
	if err != nil {
		return nil, err
	}
	view.Root = root
	if !s.valid(object) || s.nodes[object].shape == nil || view.Import < 0 || view.Import >= len(s.imports) || s.nodes[object].currentDrawImport() != s.imports[view.Import] || !s.VisibleFrom(view.Root, object) {
		return nil, errors.New("single software Skin draw requires its reached visible Geometry/import")
	}
	return s.instanceObject(view, profile, false, object)
}
