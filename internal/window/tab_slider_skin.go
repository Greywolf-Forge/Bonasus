//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "slider.h"
#include "scene.h"
#include "pointer.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"runtime/cgo"
	"strings"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type attachedSliderSkin struct {
	items                                     *attachedSliderItems
	owner                                     attachedSliderOwner
	control                                   *tabValueControl
	profile                                   theme.SliderPaint
	model                                     gfc.ScreenSlider
	fill                                      gfc.SliderFill
	fillColor, inverted, fixed                bool
	length                                    int32
	raw, value                                int32
	initialized, publishing, available        bool
	size                                      [2]int
	root, input, hit, grip, trackArt, gripArt nodeRef
	parts                                     [2]tabSliderTrackPart
	border                                    sliderSkin
	gripSkin                                  [2]sliderSkin
	report                                    SceneReport
}
type tabSliderTrackPart struct {
	clip, offset  nodeRef
	inner, filled sliderSkin
}

func (s *scene) mountTabSliderSkin(c *tabValueControl, n gfc.Node, token cgo.Handle) {
	v := s.mountAttachedSliderSkin(c, n, s.tabSliderOwner(c))
	if v == nil {
		return
	}
	c.slider = v
	s.bindAttachedSliderPointer(v, token)
}

func (s *scene) mountAttachedSliderSkin(c *tabValueControl, n gfc.Node, owner attachedSliderOwner) *attachedSliderSkin {
	if c == nil || owner.current == nil || owner.root == nil || owner.fail == nil {
		s.err = errors.New("attached slider requires an existing Range and presentation owner")
		return nil
	}
	profile, err := n.NamedStyle.SliderPaint(c.vertical)
	if err != nil {
		s.err = err
		return nil
	}
	v := &attachedSliderSkin{owner: owner, control: c, profile: profile, fixed: n.SliderWidthSet, length: n.SliderWidth,
		value: c.bounded(n.Value), size: [2]int{-1, -1}}
	flags := append([]string{profile.FillStyle}, n.Flags...)
	for _, flag := range flags {
		name := strings.TrimPrefix(flag, "GFC_")
		switch name {
		case "CF_SLIDER_FILL_UP":
			v.fill |= gfc.SliderFillUp
		case "CF_SLIDER_FILL_DOWN":
			v.fill |= gfc.SliderFillDown
		case "CF_SLIDER_FILL_ALL":
			v.fill |= gfc.SliderFillAll
		case "CF_SLIDER_FILL_COLOR":
			v.fillColor = true
		case "CF_RANGE_INVERT":
			v.inverted = true
		case "CF_SLIDER_DISCONTINUOUS", "CF_SLIDER_SNAPTO_ONDROP", "CF_SLIDER_SNAPTO_ONDRAG":
			s.err = fmt.Errorf("unsupported attached slider flag %s", flag)
			return nil
		default:
			if strings.HasPrefix(name, "CF_SLIDER_") || strings.HasPrefix(name, "CF_RANGE_") {
				s.err = fmt.Errorf("unsupported attached slider flag %s", flag)
				return nil
			}
		}
	}

	if v.inverted {
		s.err = fmt.Errorf("inverted attached slider input is not qualified")
		return nil
	}
	v.model = gfc.ScreenSlider{Length: v.length, Minimum: c.minimum, Maximum: c.maximum,
		Value: v.value, Vertical: c.vertical, Metrics: profile.Metrics, Style: profile.Style, GripStyle: profile.GripStyle}
	preferred, err := v.model.PreferredBox()
	if err != nil {
		s.err = err
		return nil
	}
	size := vec2{float32(preferred.Width), float32(preferred.Height)}

	s.set(c.node, "set_force_pass_scroll_events", false)
	s.set(c.node, "set_self_modulate", rgba{1, 1, 1, 0})
	for _, name := range []string{"slider", "grabber_area", "grabber_area_highlight"} {
		s.emptyTabStyle(c.node, name, [4]int{})
	}
	if !s.checkNativeGuard() {
		return nil
	}
	var fail C.x5_win_error
	if C.x5_slider_empty_icons(s.w.native, unsafe.Pointer(c.node), &fail) == 0 {
		s.err = errors.New(C.GoString(&fail.text[0]))
		return nil
	}
	if c.node != c.allocation {
		s.set(c.node, "set_anchors_and_offsets_preset", 15)
	}
	if v.fixed {
		width, height := profile.Metrics.ExplicitFootprint(c.vertical, v.length)
		size = vec2{float32(width), float32(height)}
		s.setTabSliderTrack(c, v.length, profile.Metrics.TrackOrigin(c.vertical))
	}
	s.set(c.allocation, "set_custom_minimum_size", size)
	v.root = s.add(c.node, "Control")
	s.set(v.root, "set_mouse_filter", 2)
	v.input = s.add(v.root, "Control")
	v.hit = s.add(v.root, "Control")
	v.grip = s.add(v.root, "Control")

	for _, node := range []nodeRef{v.input, v.hit, v.grip} {
		s.set(node, "set_mouse_filter", 0)
		s.set(node, "set_focus_mode", 0)
	}
	return v
}

func (v *attachedSliderSkin) valid(s *scene, class func(nodeRef, string) bool) bool {
	c := v.control
	if c == nil || v.owner.current == nil || v.owner.root == nil || v.owner.fail == nil || !class(v.root, "Control") || !class(v.input, "Control") || !class(v.hit, "Control") || !class(v.grip, "Control") ||
		s.borrowedNode(v.root, "get_parent") != c.node || s.borrowedNode(v.input, "get_parent") != v.root || s.borrowedNode(v.hit, "get_parent") != v.root || s.borrowedNode(v.grip, "get_parent") != v.root {
		return false
	}
	if s.integer(c.node, "get_mouse_filter") != 0 || s.integer(c.node, "is_force_pass_scroll_events") != 0 {
		return false
	}
	if !v.initialized {
		return true
	}
	if !class(v.trackArt, "Control") || !class(v.gripArt, "Control") ||
		s.borrowedNode(v.trackArt, "get_parent") != v.root || s.borrowedNode(v.gripArt, "get_parent") != v.grip {
		return false
	}
	for _, part := range v.parts {
		if !class(part.clip, "Control") || !class(part.offset, "Control") ||
			s.borrowedNode(part.clip, "get_parent") != v.trackArt || s.borrowedNode(part.offset, "get_parent") != part.clip {
			return false
		}
	}
	validSkin := func(skin sliderSkin, states []string, parent nodeRef) bool {
		if len(skin.state) != len(states) {
			return false
		}
		activeFound := skin.active == nil
		for _, state := range states {
			node := skin.state[state]
			if !class(node, "Control") || s.borrowedNode(node, "get_parent") != parent {
				return false
			}
			activeFound = activeFound || node == skin.active
		}
		return activeFound
	}
	if !validSkin(v.border, v.profile.States("Border"), v.trackArt) {
		return false
	}
	for _, skin := range v.gripSkin {
		if !validSkin(skin, tabSliderGripStates, v.gripArt) {
			return false
		}
	}
	plan, err := v.model.TrackPaint(v.raw, v.fill, v.inverted)
	if err != nil {
		return false
	}
	if plan.Draw.Width > 0 && plan.Draw.Height > 0 {
		for _, part := range v.parts {
			if !validSkin(part.inner, v.profile.States("Inner"), part.offset) ||
				!validSkin(part.filled, v.profile.States("Fill"), part.offset) {
				return false
			}
		}
	}
	return s.err == nil
}

func (v *attachedSliderSkin) valueChanged(value int32) {
	v.value = value
	if v.initialized && !v.publishing {
		v.raw = v.model.Pixel(value)
	}
}
func (v *attachedSliderSkin) refresh(s *scene) error {
	c := v.control
	unavailable := func() {
		v.available = false
		s.set(v.root, "set_visible", false)
		if s.w.sliderPointer.attached == v {
			s.w.sliderPointer = sliderPointer{}
		}
	}
	if s.integer(c.node, "is_visible_in_tree") == 0 {
		unavailable()
		return s.err
	}
	box := s.observedRect(c.allocation)
	own := s.observedRect(c.node)
	if s.err != nil {
		return s.err
	}
	size := [2]int{int(box[2]), int(box[3])}
	if size[0] <= 0 || size[1] <= 0 {
		unavailable()
		return s.err
	}
	v.available = true
	s.set(v.root, "set_visible", true)
	s.place(v.root, gfc.Rect{X: int32(box[0] - own[0]), Y: int32(box[1] - own[1]), Width: int32(size[0]), Height: int32(size[1])})
	if !v.initialized || size != v.size || v.model.Length != v.length && v.fixed {
		next := *v
		if v.items != nil {
			items := *v.items
			items.root, items.art = nil, nil
			next.items = &items
		}
		model := v.model
		model.Length = v.length
		var err error
		allocation := gfc.Rect{Width: int32(size[0]), Height: int32(size[1])}
		if next.items != nil {
			next.model, next.items.layout, err = model.InItemAllocation(allocation, next.items.definitions, next.items.profile.Metrics)
		} else {
			next.model, err = model.InControlAllocation(allocation, v.fixed)
		}
		if err != nil {
			return err
		}
		if !v.initialized || s.w.sliderPointer.attached != v {
			next.raw = next.model.Pixel(v.value)
		}
		if err = next.rebuildPaint(s); err != nil {
			var itemRoot nodeRef
			if next.items != nil {
				itemRoot = next.items.root
			}
			return errors.Join(err, s.w.destroySceneNode(next.trackArt), s.w.destroySceneNode(next.gripArt), s.w.destroySceneNode(itemRoot))
		}
		oldTrack, oldGrip := v.trackArt, v.gripArt
		var oldItems nodeRef
		if v.items != nil {
			oldItems = v.items.root
		}
		next.size, next.initialized = size, true
		*v = next
		if err = errors.Join(s.w.destroySceneNode(oldTrack), s.w.destroySceneNode(oldGrip), s.w.destroySceneNode(oldItems)); err != nil {
			return err
		}
	}
	if !v.initialized {
		return nil
	}
	return v.paint(s)
}
