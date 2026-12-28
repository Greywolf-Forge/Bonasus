//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "scene.h"
*/
import "C"

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"errors"
	"fmt"
	"runtime/cgo"
	"unsafe"
)

type formSurface struct {
	title              *gfc.ScreenWidget
	popupSerial        uint64
	content            nodeRef
	requestedPosition  [2]int32
	hasPosition        bool
	frame, art, shield nodeRef
	paintParent        nodeRef
	flow               *formFlow
	position           *formOrigin
	skin               *theme.WindowSurface
	separator          *theme.SeparatorGeometry
	name               string
	dirty              bool
	size               [2]int
	report             SceneReport
}

func (s *scene) formPanel(shield nodeRef, q gfc.PopupForm) (nodeRef, nodeRef, *formSurface) {
	skin, e := q.NamedStyle.NormalWindowSurface()
	if e != nil {
		s.err = e
		return nil, nil, nil
	}
	if skin == nil {
		s.err = fmt.Errorf("popup %d requires an active GFC Window surface, style %q", q.Serial, q.NamedStyle.Name)
		return nil, nil, nil
	}
	root := s.add(shield, "Control")
	host, padding := root, skin.Content
	if q.HasSize {

		host = s.add(root, "Control")
		s.set(host, "set_anchors_and_offsets_preset", 15)
		s.set(host, "set_clip_contents", true)
		for side, border := range skin.Border {
			padding[side] -= border
			if side >= 2 {
				border = -border
			}
			s.set(host, "set_offset", side, float64(border))
		}
	}
	contents := s.add(host, "MarginContainer")
	if !q.HasSize {
		s.set(contents, "set_anchors_and_offsets_preset", 15)
	}
	for side, name := range []string{"margin_left", "margin_top", "margin_right", "margin_bottom"} {
		s.set(contents, "add_theme_constant_override", name, padding[side])
	}
	frame := &formSurface{frame: root, shield: shield, skin: skin, name: q.NamedStyle.Name, dirty: true, popupSerial: q.Serial, requestedPosition: q.Position, hasPosition: q.HasPosition}
	s.trackSurface(frame)
	return root, contents, frame
}
func (s *scene) trackSurface(frame *formSurface) {
	s.tree.formSurfaces = append(s.tree.formSurfaces, frame)
	h := cgo.NewHandle(func(string) { frame.dirty = true })
	s.tree.textSignals = append(s.tree.textSignals, h)
	s.listenText(frame.frame, "resized", false, h)
}

func (s *scene) refreshSurfaces(surfaces []*formSurface) error {
	for _, surface := range surfaces {
		if err := errors.Join(surface.refresh(s), s.err); err != nil {
			return err
		}
	}
	return s.err
}

func (f *formSurface) refresh(s *scene) error {
	if !f.dirty {
		return nil
	}
	if f.flow != nil {
		if !f.arrange(s) {
			return s.err
		}
		s.place(f.frame, gfc.Rect{X: f.position.x, Y: f.position.y, Width: int32(f.flow.width), Height: int32(f.flow.height)})
	}
	bounds := s.observedRect(f.frame)
	if s.err != nil {
		return s.err
	}
	size := [2]int{int(bounds[2]), int(bounds[3])}
	if size[0] <= 0 || size[1] <= 0 {
		return nil
	}
	f.dirty = false
	if f.size == size {
		return nil
	}
	paintWidth, paintHeight, paintTop, paintLeft := size[0], size[1], 0, 0
	if f.separator != nil {
		r := f.separator.BarRect(int32(size[0]), int32(size[1]))
		paintLeft, paintTop, paintWidth, paintHeight = int(r[0]), int(r[1]), int(r[2]), int(r[3])
	}
	if paintWidth <= 0 || paintHeight <= 0 {
		if f.art != nil {
			C.x5_scene_destroy(s.w.native, unsafe.Pointer(f.art))
			f.art = nil
		}
		f.size = size
		return nil
	}
	if f.title != nil {
		f.title.Rect.Width, f.title.Rect.Height = int32(size[0]), int32(size[1])
		report := SceneReport{}
		art, e := s.panelControl(f.paintParent, *f.title, &report, nil, f.title.Kind != "Panel")
		if e != nil {
			return e
		}
		if f.art != nil {
			C.x5_scene_destroy(s.w.native, unsafe.Pointer(f.art))
		}
		f.art, f.report, f.size = art, report, size
		return s.err
	}
	plans, why, e := s.planLayers(f.skin.Layers, paintWidth, paintHeight, paintTop)
	if e != nil {
		return e
	}
	if f.art != nil {
		C.x5_scene_destroy(s.w.native, unsafe.Pointer(f.art))
		f.art = nil
	}
	f.size, f.report = size, SceneReport{}
	if why != "" {
		f.report.PendingGraphics = append(f.report.PendingGraphics, fmt.Sprintf("%s: %s", f.name, why))
		return nil
	}
	parent := f.paintParent
	if parent == nil {
		parent = f.frame
	}
	f.art, e = s.paintLayers(parent, plans, &f.report)
	if e == nil {
		s.set(f.art, "set_draw_behind_parent", true)
		if paintLeft != 0 {
			s.set(f.art, "set_position", vec2{float32(paintLeft), 0})
		}
	}
	return e
}
