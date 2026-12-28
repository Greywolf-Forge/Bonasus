//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"image"

	"bonasusx5/internal/presentation"
)

type mapCaptionView struct {
	container, port, camera nodeRef
	visible                 bool
}

func (u *unitScene) newCityCanvas(s *scene) nodeRef {
	node := s.add(u.container, "Node2D")
	if u.captions != nil {
		s.set(u.container, "move_child", u.captions.container, -1)
	}
	return node
}

func (l *Land) displayMapCaptions(visible bool, live presentation.OrdinaryEffectLifetimes, frame presentation.UnitFrame) error {
	u := l.units
	view := u.captions
	if !visible && view == nil {
		return nil
	}
	s := scene{w: l.window}
	if !visible {
		if live.Complete && !hasMapCaptions(live.GeneratedRoots) {
			u.captions = nil
			return l.window.destroySceneNode(view.container)
		}
		if view.visible {
			s.set(view.container, "set_visible", false)
			s.set(view.port, "set_update_mode", 0)
			view.visible = false
		}
		return s.err
	}
	if view == nil {
		view = &mapCaptionView{}
		view.container = s.add(u.container, "SubViewportContainer")
		s.compositeViewport(view.container)
		s.set(view.container, "set_mouse_filter", 2)
		s.set(view.container, "set_stretch", true)
		s.set(view.container, "set_size", vec2{float32(u.width), float32(u.height)})
		view.port = s.add(view.container, "SubViewport")
		s.set(view.port, "set_transparent_background", true)
		s.copyProperty(u.port, "find_world_3d", view.port, "set_world_3d")
		view.camera = s.add(view.port, "Camera3D")
		s.set(view.camera, "set_cull_mask", mapCaptionLayer)
		s.set(view.camera, "make_current")
		if s.err == nil {
			s.err = l.window.setSourceDisplayTargetProfile(view.port, u.sourceDisplayProfile)
		}
		if s.err != nil {
			return errors.Join(s.err, l.window.destroySceneNode(view.container))
		}
		u.captions = view
	}
	if !view.visible {
		s.set(view.container, "set_visible", true)
		s.set(view.port, "set_update_mode", 4)
		view.visible = true
	}
	s.applyPerspective(view.camera, frame.Camera, image.Pt(l.report.Width, l.report.Height), float64(frame.PlotSize))
	return s.err
}

func hasMapCaptions(roots []presentation.GeneratedModelRootIdentity) bool {
	for _, root := range roots {
		if root.Namespace == presentation.GeneratedModelMapSign {
			return true
		}
	}
	return false
}
