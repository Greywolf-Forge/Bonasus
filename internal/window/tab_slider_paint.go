//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "pointer.h"
#include "texture.h"
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

var tabSliderGripStates = []string{"Default", "Press", "Rollover", "Disable", "Focus", "FocusPress", "FocusRollover", "FocusDisable", "Winoff", "WinoffPress", "WinoffRollover", "WinoffDisable"}

func (v *attachedSliderSkin) rebuildPaint(s *scene) error {

	v.trackArt, v.gripArt = nil, nil
	v.parts = [2]tabSliderTrackPart{}
	v.border = sliderSkin{}
	v.gripSkin = [2]sliderSkin{}
	v.report = SceneReport{}
	v.trackArt = s.add(v.root, "Control")
	s.set(v.trackArt, "set_mouse_filter", 2)

	s.set(v.root, "move_child", v.trackArt, 0)
	v.gripArt = s.add(v.grip, "Control")
	s.set(v.gripArt, "set_mouse_filter", 2)
	p, err := v.model.TrackPaint(v.raw, v.fill, v.inverted)
	if err != nil {
		return err
	}
	draw := gfc.Rect{Width: p.Draw.Width, Height: p.Draw.Height}
	fillPart := "Fill"
	if v.fillColor {
		fillPart = "FillColor"
	}
	for i := range v.parts {
		part := &v.parts[i]
		*part = tabSliderTrackPart{clip: s.add(v.trackArt, "Control")}
		s.set(part.clip, "set_mouse_filter", 2)
		part.offset = s.add(part.clip, "Control")
		s.set(part.offset, "set_mouse_filter", 2)
		if draw.Width > 0 && draw.Height > 0 {
			part.inner = s.sliderSkinLayers(part.offset, draw, "slider.Inner.", v.profile.States("Inner"),
				func(key string) ([]theme.PanelLayer, error) { return v.profile.Layers("Inner", key), nil }, &v.report)
			part.filled = s.sliderSkinLayers(part.offset, draw, "slider."+fillPart+".", v.profile.States(fillPart),
				func(key string) ([]theme.PanelLayer, error) { return v.profile.Layers(fillPart, key), nil }, &v.report)
		}
	}
	v.border = s.sliderSkinLayers(v.trackArt, v.model.Track(), "slider.Border.", v.profile.States("Border"),
		func(key string) ([]theme.PanelLayer, error) { return v.profile.Layers("Border", key), nil }, &v.report)
	grip := v.model.Grip(v.raw)
	grip.X, grip.Y = 0, 0

	for i := range v.gripSkin {
		rollover := i != 0
		v.gripSkin[i] = s.sliderSkinLayers(v.gripArt, grip, "slider.Grip.", tabSliderGripStates,
			func(key string) ([]theme.PanelLayer, error) { return v.profile.GripLayers(key, rollover) }, &v.report)
	}
	if s.err != nil {
		return s.err
	}
	return v.rebuildItemPaint(s)
}

func (v *attachedSliderSkin) paint(s *scene) error {
	if !s.checkNativeGuard() {
		return s.err
	}
	var active C.int
	var hover unsafe.Pointer
	var fail C.x5_win_error
	if C.x5_button_window_focus(s.w.native, unsafe.Pointer(v.owner.root(s)), &active, &fail) == 0 ||
		C.x5_hover_control(s.w.native, unsafe.Pointer(v.owner.root(s)), &hover, &fail) == 0 {
		return errors.New(C.GoString(&fail.text[0]))
	}
	c := v.control
	disabled := s.integer(c.node, "is_editable") == 0
	focused := s.integer(c.node, "has_focus") != 0
	held := s.w.sliderPointer.attached == v
	base := ""
	if active == 0 {
		base = "Winoff"
	} else if focused || held {
		base = "Focus"
	}
	if disabled {
		base += "Disable"
	}
	border := base
	if border == "" {
		border = "Default"
	}
	over := nodeRef(hover)
	trackHover := over == v.input || over == v.hit || over == c.node || over == v.grip
	gripHover := over == v.grip
	state := func(over bool, track bool) string {
		key := base
		if !disabled {
			if active == 0 {
				if held || over {
					if track || !held {
						key = "WinoffRollover"
					} else {
						key = "WinoffPress"
					}
				}
			} else if held {
				key += "Press"
			} else if over {
				key += "Rollover"
			}
		}
		if key == "" {
			key = "Default"
		}
		return key
	}
	trackState, gripState := state(trackHover, true), state(gripHover, false)
	plan, err := v.model.TrackPaint(v.raw, v.fill, v.inverted)
	if err != nil {
		return err
	}
	for i := range v.parts {
		part := &v.parts[i]
		if i >= len(plan.Passes) {
			s.set(part.clip, "set_visible", false)
			continue
		}
		pass := plan.Passes[i]
		clip := plan.Draw
		if pass.Clip != nil {
			clip = *pass.Clip
		}
		s.set(part.clip, "set_visible", true)
		s.set(part.clip, "set_clip_contents", pass.Clip != nil)
		s.place(part.clip, clip)
		s.place(part.offset, gfc.Rect{X: plan.Draw.X - clip.X, Y: plan.Draw.Y - clip.Y, Width: plan.Draw.Width, Height: plan.Draw.Height})
		if pass.Filled {
			part.inner.show(s, "")
			part.filled.show(s, trackState)
		} else {
			part.filled.show(s, "")
			part.inner.show(s, trackState)
		}
	}
	v.border.show(s, border)
	index := 0
	if gripHover {
		index = 1
	}
	v.gripSkin[1-index].show(s, "")
	v.gripSkin[index].show(s, gripState)
	bounds, err := v.pointerBounds()
	if err != nil {
		return err
	}
	s.place(v.input, bounds)
	s.place(v.hit, v.model.HitTrack())
	s.place(v.grip, v.model.Grip(v.raw))
	if s.err != nil {
		return s.err
	}
	return v.paintItems(s, disabled, active == 0)
}
