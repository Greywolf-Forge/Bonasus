//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"
	"math"
	"unicode/utf16"
)

type titleProjection struct {
	font                 *titleFont
	inset, natural, last int
	plain                bool
	shown                string
}

func (l *tabLabel) refreshTitle(s *scene, width float32) error {
	if s.err != nil {
		return s.err
	}
	p := l.title
	if p == nil || !(width >= 0 && float64(width) <= math.MaxInt32) || math.Trunc(float64(width)) != float64(width) {
		return fmt.Errorf("TitleBar label has invalid allocation %g", width)
	}
	if p.last == int(width) || width == 0 {
		return nil
	}
	text := l.text
	available := int(width) - p.inset
	if p.natural > available && text != "" {
		if !p.plain {
			return fmt.Errorf("TitleBar overflow needs measured multi-run text on %s", l.style.Name)
		}
		units := utf16.Encode([]rune(text))
		plan, err := s.boundCharCrop(p.font, units, available)
		if err != nil {
			return err
		}
		if plan.Cropped {
			text = croppedCaption(units, plan)
		}
	}
	if text != p.shown {
		if plain := s.setFaceCaption(l.caption, text, 1, l.style); s.err != nil {
			return s.err
		} else if plain != text {
			return fmt.Errorf("TitleBar cropped text changed font runs")
		}
		p.shown = text
	}
	p.last = int(width)
	return nil
}
