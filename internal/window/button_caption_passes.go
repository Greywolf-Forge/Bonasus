//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"
	"image"
	"strings"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/caption"
	"bonasusx5/internal/gfc/theme"
)

type sourceCaptionText struct {
	passes        [2]theme.ButtonCaptionPasses
	foreground    [2]string
	shadow, plain string
}
type sourceButtonCaption struct {
	prepared     sourceCaptionText
	text, shadow nodeRef
}

func (w *Window) validateOrdinaryButtonCaption(style theme.Style, text string) error {
	if strings.Contains(text, "<img=") {
		return fmt.Errorf("ordinary button caption inline art requires source shadow qualification")
	}
	var failure error
	face := func(role int, suffix string) (string, string) {
		if _, err := style.NumericFont(role, suffix); err != nil && failure == nil {
			failure = err
		}
		return "", ""
	}
	caption.FormatStyled(text, 1, false, nil, face)
	return failure
}
func (s *scene) prepareSourceButtonCaption(style theme.Style, text string) (p sourceCaptionText, err error) {
	if err = s.w.validateOrdinaryButtonCaption(style, text); err != nil {
		return p, err
	}
	for i := range p.passes {
		p.passes[i], err = style.ButtonCaptionPasses(i != 0)
		if err != nil {
			return p, err
		}
		format := caption.FormatStyled
		if p.passes[i].TextSourceAlpha {
			format = caption.FormatSourceAlpha
		}
		p.foreground[i], p.plain = format(text, 1, false, s.w.glyphForeground, s.faceSpan(style))
	}
	pair := &s.w.font.game
	shadow := func(part string, role int) string {
		return projectGameCaptionPass(part, role, pair.source, pair.smallTag, pair.largeTag, true)
	}
	p.shadow, _ = caption.FormatForcedColor(text, 1, false, shadow, s.faceSpan(style))
	return p, s.err
}
func (c *sourceButtonCaption) install(s *scene, parent nodeRef, font *titleFont, text sourceCaptionText) {
	if c.shadow == nil {
		c.shadow = s.titleLabel(parent, &font.face)
		c.text = s.titleLabel(parent, &font.face)
		for _, node := range []nodeRef{c.shadow, c.text} {
			s.set(node, "add_theme_color_override", "font_shadow_color", rgba{0, 0, 0, 0})
		}
	}
	c.prepared = text
	s.set(c.shadow, "set_text", text.shadow)
	s.set(c.text, "set_text", text.foreground[0])
}
func (c *sourceButtonCaption) paint(s *scene, colors theme.ButtonCaptionColors, disabled bool) error {
	mode := 0
	if disabled {
		mode = 1
	}
	pass := c.prepared.passes[mode]
	if pass.TextSourceAlpha {
		colors.Text[3] = 255
	}
	if pass.ShadowSourceAlpha {
		colors.Shadow[3] = 255
	}
	color := func(v [4]uint8) rgba {
		return rgba{float32(v[0]) / 255, float32(v[1]) / 255, float32(v[2]) / 255, float32(v[3]) / 255}
	}
	s.set(c.text, "set_text", c.prepared.foreground[mode])
	s.set(c.text, "add_theme_color_override", "default_color", color(colors.Text))
	s.set(c.shadow, "add_theme_color_override", "default_color", color(colors.Shadow))
	s.set(c.shadow, "set_visible", pass.ShadowDraw)
	return s.err
}
func (c *sourceButtonCaption) place(s *scene, body image.Rectangle) {
	place := func(node nodeRef, r image.Rectangle) {
		s.place(node, gfc.Rect{X: int32(r.Min.X), Y: int32(r.Min.Y), Width: int32(max(0, r.Dx())), Height: int32(max(0, r.Dy()))})
	}
	place(c.text, body)
	place(c.shadow, body.Add(image.Pt(1, 1)))
}
func (c *sourceButtonCaption) valid(s *scene, parent nodeRef, class func(nodeRef, string) bool) bool {
	return c != nil && class(c.text, "RichTextLabel") && class(c.shadow, "RichTextLabel") &&
		s.borrowedNode(c.text, "get_parent") == parent && s.borrowedNode(c.shadow, "get_parent") == parent
}
