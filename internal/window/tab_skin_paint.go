//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "scene.h"
*/
import "C"

import (
	"fmt"
	"image"
	"unsafe"

	"bonasusx5/internal/gfc/theme"
)

func (v *tabSkin) paintNow(s *scene) error {
	v.report = SceneReport{}
	for i := range v.headers {
		h := &v.headers[i]
		outer := v.geometry.Headers[i]
		s.set(h.frame, "set_visible", !outer.Empty())
		if outer.Empty() {
			if h.art == nil {
				h.art = s.add(h.frame, "Control")
				s.set(h.art, "set_mouse_filter", 2)
			}
			continue
		}
		s.place(h.frame, rectFromImage(outer))
		state := theme.TabItemState{
			Selected: i == v.selected, Hover: i == v.hover, Pressed: i == v.pressed,
			ItemDisabled: v.disabled[i], Inactive: v.inactive, Focus: v.focused,
		}
		item := v.paint.Item(i, len(v.headers))
		layers := item.Layers(state)
		var margin [4]int
		if v.geometry.CutIndex == i+1 {
			layers, margin = item.EndCut(state)
		}
		clip := image.Rectangle{Min: outer.Min.Add(image.Pt(margin[0], margin[1])), Max: outer.Max.Sub(image.Pt(margin[2], margin[3]))}
		s.set(h.clip, "set_visible", !clip.Empty())
		if !clip.Empty() {
			s.place(h.clip, rectFromImage(clip.Sub(outer.Min)))
		}
		plans, why, err := s.planLayers(layers, outer.Dx(), outer.Dy(), 0)
		if err != nil {
			return err
		}
		if why != "" {
			return fmt.Errorf("source Tab %d header %d: %s", v.id, i, why)
		}
		if h.art != nil {
			if !s.checkNativeGuard() {
				return s.err
			}
			C.x5_scene_destroy(s.w.native, unsafe.Pointer(h.art))
			h.art = nil
		}
		h.art, err = s.paintLayers(h.frame, plans, &v.report)
		if err != nil {
			return err
		}
		s.place(h.art, rectFromImage(image.Rect(0, 0, outer.Dx(), outer.Dy())))
		s.set(h.frame, "move_child", h.art, 0)

		prepared, err := v.paint.Caption(state)
		if err != nil {
			return err
		}
		font, err := s.w.titleFont(prepared.Face)
		if err != nil {
			return err
		}
		s.styleTitleLabel(h.caption, &font.face)
		s.setFaceCaption(h.caption, v.texts[i], 1, v.paint.Style)

		s.set(h.caption, "add_theme_color_override", "font_shadow_color", rgba{})
		s.titleColors(h.caption, prepared)
		s.place(h.caption, rectFromImage(v.geometry.Texts[i].Sub(clip.Min)))
	}

	for i, h := range v.headers {
		if i != v.selected {
			s.set(v.root, "move_child", h.frame, -1)
		}
	}
	if v.selected >= 0 && v.selected < len(v.headers) {
		s.set(v.root, "move_child", v.headers[v.selected].frame, -1)
	}
	if v.frameArt != nil {
		if !s.checkNativeGuard() {
			return s.err
		}
		C.x5_scene_destroy(s.w.native, unsafe.Pointer(v.frameArt))
		v.frameArt = nil
	}
	v.frameArt = s.add(v.root, "Node2D")
	if len(v.headers) == 0 {
		return s.err
	}
	owner := v.selected
	if owner < 0 || owner >= len(v.headers) {
		owner = 0
	}
	bounds := v.geometry.Frame
	plans, why, err := s.planLayers(v.paint.Item(owner, len(v.headers)).FrameLayers(false, v.inactive), bounds.Dx(), bounds.Dy(), 0)
	if err != nil {
		return err
	}
	if why != "" {
		return fmt.Errorf("source Tab %d frame: %s", v.id, why)
	}

	var painted image.Rectangle
	for _, p := range plans {
		r := p.dest
		lo := image.Pt(int(r.X), int(r.Y)).Add(bounds.Min)
		painted = painted.Union(image.Rectangle{Min: lo, Max: lo.Add(image.Pt(int(r.Width), int(r.Height)))})
	}
	pieces := []image.Rectangle{painted.Intersect(image.Rect(0, 0, v.size[0], v.size[1]))}
	for _, cut := range v.geometry.Headers {
		if !cut.Empty() {
			pieces = borderClip(pieces, cut)
		}
	}
	for _, piece := range pieces {
		if piece.Empty() {
			continue
		}
		clip := s.add(v.frameArt, "Control")
		s.set(clip, "set_mouse_filter", 2)
		s.set(clip, "set_clip_contents", true)
		s.place(clip, rectFromImage(piece))
		art, err := s.paintLayers(clip, plans, &v.report)
		if err != nil {
			return err
		}
		s.place(art, rectFromImage(bounds.Sub(piece.Min)))
	}
	for i, r := range v.geometry.Arrows {
		if r.Empty() {
			continue
		}
		dir := 2*i - 1
		state := "Default"
		switch {
		case i == 0 && v.geometry.First == 0 || i == 1 && v.geometry.First == v.geometry.LastFirst:
			state = "Disable"
		case dir == v.arrowPress && dir == v.arrowHover:
			state = "Press"
		case dir == v.arrowHover:
			state = "Rollover"
		}
		layers, err := v.paint.ArrowLayers(i == 1, state)
		if err != nil {
			return err
		}
		plans, why, err := s.planLayers(layers, r.Dx(), r.Dy(), 0)
		if err != nil {
			return err
		}
		if why != "" {
			return fmt.Errorf("source Tab %d arrow %d: %s", v.id, i, why)
		}
		clip := s.add(v.frameArt, "Control")
		s.set(clip, "set_mouse_filter", 2)
		s.set(clip, "set_clip_contents", true)
		s.place(clip, rectFromImage(r))
		art, err := s.paintLayers(clip, plans, &v.report)
		if err != nil {
			return err
		}
		s.place(art, rectFromImage(r.Sub(r.Min)))
	}
	return s.err
}
