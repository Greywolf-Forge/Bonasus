//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"
	"image"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type tabToggleCaption struct {
	trailing int
	sourceButtonCaption
	geometry              theme.ButtonAttachment
	palette               theme.ButtonCaptionPalette
	clip                  nodeRef
	crop                  *sourceCaptionCrop
	natural, bitmap       image.Point
	lastSize              image.Point
	lastState             int
	lastDown, initialized bool
}

func (t *tabToggleSkin) mountCaption(s *scene, n gfc.Node) error {
	return t.mountOwnedCaption(s, n.NamedStyle, n.Text, true, s.tabToggleOwner())
}

func (t *tabToggleSkin) mountOwnedCaption(s *scene, style theme.Style, text string, preferredMinimum bool, owner toggleVisualOwner) error {
	if err := t.createCaption(s, style, text, preferredMinimum); err != nil {
		return err
	}
	return t.observeCaptionResize(s, owner)
}

func (t *tabToggleSkin) createCaption(s *scene, style theme.Style, text string, preferredMinimum bool) error {
	var assigned *image.Point
	if !preferredMinimum {
		r := s.observedRect(t.control)
		p := image.Pt(int(r[2]), int(r[3]))
		assigned = &p
	}
	c, size, err := s.prepareToggleCaption(style, text, assigned)
	if err != nil {
		return err
	}
	return t.createPreparedCaption(s, c, size, preferredMinimum)
}

func (s *scene) prepareToggleCaption(style theme.Style, text string, assigned *image.Point) (*tabToggleCaption, image.Point, error) {
	query, err := s.queryToggle(style, text)
	if err != nil {
		return nil, image.Point{}, err
	}
	g, preferred, font := query.geometry, query.preferred, query.font
	if g.Horizontal != "GFC_CF_BUTTON_LEFT" || g.Vertical != "GFC_CF_BUTTON_VCENTER" {
		return nil, image.Point{}, fmt.Errorf("toggle content alignment requires source adapter: %s/%s", g.Horizontal, g.Vertical)
	}
	c := &tabToggleCaption{geometry: g, natural: query.natural, bitmap: query.bitmap, lastState: -1}
	_, _, icon, err := g.Content.Place(preferred, c.natural, c.bitmap, false, false)
	if err != nil {
		return nil, image.Point{}, err
	}

	if icon.Min.X != g.Content.Border[0] || g.Content.PressImage.X != 0 {
		return nil, image.Point{}, fmt.Errorf("toggle glyph horizontal placement requires source adapter")
	}
	c.palette, err = style.ButtonCaptionPalette()
	if err != nil {
		return nil, image.Point{}, err
	}
	c.crop, err = s.prepareCaptionCrop(style, text, font)
	if err != nil {
		return nil, image.Point{}, err
	}
	size := preferred
	if assigned != nil {
		size = *assigned
	}
	available, err := g.Content.AvailableText(size, c.bitmap)
	if err != nil {
		return nil, image.Point{}, err
	}
	c.prepared, _, err = c.crop.project(s, c.natural, available.X)
	if err != nil {
		return nil, image.Point{}, err
	}
	return c, size, s.err
}

func (t *tabToggleSkin) mountPreparedCaption(s *scene, c *tabToggleCaption, assigned image.Point, preferredMinimum bool, owner toggleVisualOwner) error {
	if err := t.createPreparedCaption(s, c, assigned, preferredMinimum); err != nil {
		return err
	}
	return t.observeCaptionResize(s, owner)
}

func (t *tabToggleSkin) createPreparedCaption(s *scene, c *tabToggleCaption, assigned image.Point, preferredMinimum bool) error {
	s.set(t.control, "set_text", "")
	s.set(t.control, "set_accessibility_name", c.crop.full.plain)
	if preferredMinimum {
		s.set(t.control, "set_custom_minimum_size", vec2{float32(assigned.X), float32(assigned.Y)})
	} else {

		s.set(t.control, "set_custom_minimum_size", vec2{})
	}
	c.clip = s.add(t.control, "Control")
	s.set(c.clip, "set_mouse_filter", 2)
	s.set(c.clip, "set_clip_contents", true)
	c.sourceButtonCaption.install(s, c.clip, c.crop.font, c.prepared)
	t.caption = c
	if err := c.place(s, t.control, assigned, false); err != nil {
		return err
	}
	return s.err
}

func (t *tabToggleSkin) observeCaptionResize(s *scene, owner toggleVisualOwner) error {
	s.noticeRetained(t.control, "resized", func() {
		if !owner.current() {
			return
		}
		view := owner.scene()
		owner.fail(&view, t.refreshCaption(&view))
	}, owner.keepSignal)
	return s.err
}

func (c *tabToggleCaption) place(s *scene, control nodeRef, size image.Point, down bool) error {
	available, err := c.geometry.Content.AvailableText(size, c.bitmap)
	if err != nil {
		return err
	}
	prepared, extent, err := c.crop.project(s, c.natural, max(0, available.X-c.trailing))
	if err != nil {
		return err
	}
	clip, text, icon, err := c.geometry.Content.Place(size, extent, c.bitmap, false, down)
	if err != nil {
		return err
	}
	if prepared != c.prepared {
		c.sourceButtonCaption.install(s, c.clip, c.crop.font, prepared)
		c.initialized = false
	}
	c.lastSize, c.lastDown = size, down
	if clip.Empty() {
		s.set(c.clip, "set_visible", false)
		return s.err
	}
	s.set(c.clip, "set_visible", true)
	s.place(c.clip, gfc.Rect{X: int32(clip.Min.X), Y: int32(clip.Min.Y), Width: int32(clip.Dx()), Height: int32(clip.Dy())})
	body := text.Sub(clip.Min)
	c.sourceButtonCaption.place(s, body)

	s.set(control, "add_theme_constant_override", "check_v_offset", icon.Min.Y-(size.Y-c.bitmap.Y)/2)
	c.lastSize, c.lastDown = size, down
	return s.err
}

func (t *tabToggleSkin) refreshCaption(s *scene) error {
	c := t.caption
	if c == nil {
		return s.err
	}
	r := s.observedRect(t.control)
	size := image.Pt(int(r[2]), int(r[3]))
	active := t.windowActive
	checked := s.integer(t.control, "is_pressed") != 0
	disabled := s.integer(t.control, "is_disabled") != 0
	over := active && s.integer(t.control, "is_hovered") != 0
	state := 0
	if !active {
		state = 24
	}
	if checked {
		if active {
			state = 8
		} else {
			state = 28
		}
	}
	if active && s.integer(t.control, "has_focus") != 0 {
		state += 4
	}
	switch {
	case disabled:
		state += 2
	case active && t.down:
		state++
	case over:
		state += 3
	}
	down := active && t.down || checked
	if c.lastSize != size || c.lastDown != down {
		if err := c.place(s, t.control, size, down); err != nil {
			return err
		}
	}
	if !c.initialized || c.lastState != state {
		colors, err := c.palette.Resolve(state, over)
		if err != nil {
			return err
		}
		if err := c.sourceButtonCaption.paint(s, colors, disabled); err != nil {
			return err
		}
		c.lastState, c.initialized = state, true
	}
	return s.err
}

func (t *DialogTree) validTabToggle(s *scene, key gfc.PaintTarget, c *tabValueControl, class func(nodeRef, string) bool) bool {
	d, ok := t.frame.Dialog(key.Owner)
	if !ok || key.Index < 0 || key.Index >= len(d.Nodes) || c == nil || t.tabMount == nil || c.key != key || c.node != t.tabMount.nodes[key] {
		return false
	}
	n := d.Nodes[key.Index]
	if n.Kind != "CheckBox" && n.Kind != "RadioButton" {
		return false
	}
	if n.NamedStyle.Name == "" {
		return c.toggle == nil
	}
	if c.toggle == nil || c.toggle.control != c.node || c.toggle.caption == nil {
		return false
	}
	p := c.toggle.caption
	return class(c.node, "CheckBox") && class(p.clip, "Control") &&
		s.borrowedNode(p.clip, "get_parent") == c.node && p.sourceButtonCaption.valid(s, p.clip, class) && s.err == nil
}
