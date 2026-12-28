//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"fmt"
	"math"
	"slices"
)

type tabLabel struct {
	wrapWidth   int32
	flags       []string
	fixedBounds bool

	titleBar       bool
	title          *titleProjection
	defaultFloor   [2]int
	preferred      [2]int32
	frame, caption nodeRef
	text           string
	style          theme.Style
	disabled       bool
}

func (m *tabMount) validLabel(key gfc.PaintTarget, class func(nodeRef, string) bool) bool {
	l := m.labels[key]
	return l != nil && l.frame == m.nodes[key] && class(l.frame, "Control") && class(l.caption, "RichTextLabel")
}

func (s *scene) mountTabLabel(frame nodeRef, key gfc.PaintTarget, n gfc.Node) {
	l := &tabLabel{
		wrapWidth: n.LabelWrapWidth, flags: n.Flags, fixedBounds: n.Bounds != nil,
		frame: frame, caption: s.add(frame, "RichTextLabel"),
		text: n.Text, style: n.NamedStyle, disabled: n.Disabled,
	}
	if err := l.setDefaultFloor(n.LabelDefaultSize()); err != nil {
		s.err = err
		return
	}
	m := s.tree.tabMount
	if m.labels == nil {
		m.labels = make(map[gfc.PaintTarget]*tabLabel)
	}
	m.labels[key] = l
	s.set(frame, "set_clip_contents", true)
	s.set(frame, "set_mouse_filter", 2)
	l.paint(s)
}

func (l *tabLabel) setDefaultFloor(enabled bool) error {
	if !enabled {
		l.defaultFloor = [2]int{}
		return nil
	}
	floor, err := l.style.LabelDefaultSize()
	if err == nil {
		l.defaultFloor = floor
	}
	return err
}

func (l *tabLabel) paint(s *scene) {
	state := "Default"
	if l.disabled {
		state = "Disable"
	}
	ink, err := l.style.TitleCaption(state)
	if err != nil {
		s.err = err
		return
	}
	offState := "Winoff"
	if l.disabled {
		offState = "WinoffDisable"
	}
	off, err := l.style.TitleCaption(offState)
	if err != nil {
		s.err = err
		return
	}
	if off != ink {
		why := l.style.Name + ": label has distinct Winoff caption"
		if !slices.Contains(s.tree.report.PendingGraphics, why) {
			s.tree.report.PendingGraphics = append(s.tree.report.PendingGraphics, why)
		}
	}
	font, err := s.w.titleFont(ink.Face)
	if err != nil {
		s.err = err
		return
	}
	s.styleTitleLabel(l.caption, &font.face)
	plain := s.setFaceCaption(l.caption, l.text, 1, l.style)
	color := func(c [4]uint8) rgba {
		return rgba{float32(c[0]) / 255, float32(c[1]) / 255, float32(c[2]) / 255, float32(c[3]) / 255}
	}
	s.set(l.caption, "add_theme_color_override", "default_color", color(ink.Foreground))
	shadow := rgba{}
	if ink.ShadowDraw {
		shadow = color(ink.Shadow)
	}
	s.set(l.caption, "add_theme_color_override", "font_shadow_color", shadow)
	s.set(l.caption, "add_theme_constant_override", "shadow_offset_x", 1)
	s.set(l.caption, "add_theme_constant_override", "shadow_offset_y", 1)

	probe := font.probe
	s.set(probe, "set_autowrap_mode", 0)
	s.setFaceCaption(probe, l.text, 1, l.style)
	extent := [2]int{s.integer(probe, "get_content_width"), s.integer(probe, "get_content_height")}
	if l.wrapWidth > 0 && extent[0] > int(l.wrapWidth) {
		s.set(probe, "set_autowrap_mode", 3)
		s.set(probe, "set_size", vec2{float32(l.wrapWidth), 600})
		s.setFaceCaption(probe, l.text, 1, l.style)
		extent = [2]int{int(l.wrapWidth), s.integer(probe, "get_content_height")}
		s.set(probe, "set_autowrap_mode", 0)
		s.set(l.caption, "set_autowrap_mode", 3)
	}
	margins, _, _, err := l.style.AttachmentBox(false)
	if err != nil {
		s.err = err
		return
	}
	align, err := l.style.LabelAlignment(l.flags...)
	if err != nil {
		s.err = err
		return
	}
	if l.titleBar {
		align[1] = 0.5
	}
	var size [2]int
	for axis, a := range align {
		size[axis] = max(0, margins[axis]+extent[axis]+margins[axis+2])
		if size[axis] > math.MaxInt32 {
			s.err = fmt.Errorf("unrepresentable Tab label %s extent", l.style.Name)
			return
		}
		origin := float64(margins[axis]+ink.Offset[axis]) - a*float64(size[axis])
		s.set(l.caption, "set_anchor", axis, a)
		s.set(l.caption, "set_anchor", axis+2, a)
		s.set(l.caption, "set_offset", axis, origin)
		s.set(l.caption, "set_offset", axis+2, origin+float64(extent[axis]))
	}
	minimum := [2]int{max(size[0], l.defaultFloor[0]), max(size[1], l.defaultFloor[1])}
	l.preferred = [2]int32{int32(minimum[0]), int32(minimum[1])}
	if l.fixedBounds || l.titleBar {

		minimum = [2]int{}
	}
	if l.titleBar {
		l.title = &titleProjection{font: font, inset: margins[0] + margins[2], natural: extent[0], plain: plain == l.text && s.w.glyphForeground(l.text, -1) == l.text, shown: l.text, last: -1}
	}
	s.set(l.frame, "set_custom_minimum_size", vec2{float32(minimum[0]), float32(minimum[1])})
}
