//go:build libgodot && linux && amd64 && cgo

package window

import (
	"image"

	"bonasusx5/internal/gfc"
)

func (s *scene) screenButtonCaption(node nodeRef, v gfc.ScreenWidget) (*attachedButtonContent, error) {
	standard, err := v.NamedStyle.StandardButtonPaint()
	if err != nil {
		return nil, err
	}
	label, err := v.NamedStyle.LabelButtonPaint()
	if err != nil {
		return nil, err
	}
	if !standard && !label {
		return nil, nil
	}
	if err := v.NamedStyle.SingleLineButtonCaption(); err != nil {
		return nil, err
	}
	g, err := v.NamedStyle.AttachedButton()
	if err != nil {
		return nil, err
	}
	extent, font, err := s.attachedButtonText(v.NamedStyle, v.Text)
	if err != nil {
		return nil, err
	}
	c := &attachedButtonContent{
		geometry: g, style: v.NamedStyle, text: true, control: node,
		natural: image.Pt(extent[0], extent[1]), clip: s.add(node, "Control"),
	}
	s.set(c.clip, "set_mouse_filter", 2)
	s.set(c.clip, "set_clip_contents", true)
	if err := c.setCaption(s, v.Text, font); err != nil {
		return nil, err
	}

	s.set(node, "set_text", "")
	if err := s.skinFlowButton(&buttonVisual{control: node, content: c}, c.body, v.NamedStyle, v.Name, nil); err != nil {
		return nil, err
	}
	return c, s.err
}
