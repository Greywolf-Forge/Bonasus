//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc/theme"
	"fmt"
	"image"
	"math"
)

type toggleQuery struct {
	geometry                   theme.ButtonAttachment
	natural, bitmap, preferred image.Point
	font                       *titleFont
}

func (s *scene) queryToggle(style theme.Style, text string) (q toggleQuery, err error) {
	q.geometry, err = style.AttachedButton()
	if err != nil {
		return q, err
	}
	face, _, err := style.FormButtonSize()
	if err != nil {
		return q, err
	}
	q.font, err = s.w.titleFont(face)
	if err != nil {
		return q, err
	}
	q.bitmap = image.Pt(q.geometry.ImageSize[0], q.geometry.ImageSize[1])
	if text != "" {
		err = s.withFontProbe(q.font, false, func(p fontProbe) error {
			p.set(s, "set_autowrap_mode", 0)
			p.set(s, "set_use_bbcode", true)
			p.set(s, "set_horizontal_alignment", 0)
			n := p.node(s)
			if s.err != nil {
				return s.err
			}
			s.setFaceCaption(n, text, 1, style)
			width := s.integer(p.node(s), "get_content_width")
			height := s.integer(p.node(s), "get_content_height")
			if s.err != nil {
				return s.err
			}
			if width < 0 || height < 0 || width > math.MaxInt32 || height > math.MaxInt32 {
				return fmt.Errorf("invalid mixed button text extent %d,%d", width, height)
			}
			q.natural = image.Pt(width, height)
			return nil
		})
		if err != nil {
			return q, err
		}
	}
	_, _, union, err := q.geometry.Content.ImageText(q.natural, q.bitmap)
	if err != nil {
		return q, err
	}
	q.preferred, err = q.geometry.Preferred(union.Size())
	return q, err
}
