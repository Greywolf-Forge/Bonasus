//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"
	"image"
	"math"
	"strings"
	"unicode/utf16"

	"bonasusx5/internal/gfc/caption"
	"bonasusx5/internal/gfc/theme"
)

type sourceCaptionCrop struct {
	style        theme.Style
	font         *titleFont
	full         sourceCaptionText
	text         string
	units        []uint16
	enabled      bool
	mode         caption.CropMode
	profileError error
	last         caption.CharCrop
	projected    sourceCaptionText
	hasPlan      bool
}

func (s *scene) prepareCaptionCrop(style theme.Style, text string, font *titleFont) (*sourceCaptionCrop, error) {
	full, err := s.prepareSourceButtonCaption(style, text)
	if err != nil {
		return nil, err
	}
	mode, enabled, err := style.ButtonCrop()
	if err != nil {
		return nil, err
	}
	p := &sourceCaptionCrop{style: style, font: font, full: full, text: text, enabled: enabled, mode: mode}
	if !enabled || text == "" {
		return p, nil
	}
	if full.plain != text || s.w.glyphForeground(text, -1) != text {
		p.profileError = fmt.Errorf("ordinary char crop requires one plain font run")
		return p, nil
	}
	p.units = utf16.Encode([]rune(text))
	for _, unit := range p.units {
		if _, err := s.captionCropAdvance(font, unit); err != nil {
			p.profileError = err
			break
		}
	}
	return p, nil
}

func (p *sourceCaptionCrop) project(s *scene, natural image.Point, available int) (sourceCaptionText, image.Point, error) {
	if !p.enabled || p.text == "" {
		return p.full, natural, nil
	}
	if available < math.MinInt32 || available > math.MaxInt32 {
		return sourceCaptionText{}, image.Point{}, fmt.Errorf("button crop width outside source coordinates")
	}
	if p.profileError != nil {

		if natural.X <= available {
			return p.full, natural, nil
		}
		return sourceCaptionText{}, image.Point{}, p.profileError
	}
	plan, err := s.boundCaptionCrop(p.font, p.units, available, p.mode)
	if err != nil {
		return sourceCaptionText{}, image.Point{}, err
	}

	width := math.Ceil(plan.Width)
	if math.IsNaN(width) || math.IsInf(width, 0) || width < math.MinInt32 || width > math.MaxInt32 {
		return sourceCaptionText{}, image.Point{}, fmt.Errorf("button crop extent outside finite source coordinates")
	}
	extent := image.Pt(int(width), natural.Y)
	if p.hasPlan && p.last == plan {
		return p.projected, extent, nil
	}
	prepared := p.full
	if plan.Cropped {
		text := croppedCaption(p.units, plan)
		prepared, err = s.prepareSourceButtonCaption(p.style, text)
		if err != nil {
			return sourceCaptionText{}, image.Point{}, err
		}
		if prepared.plain != text {
			return sourceCaptionText{}, image.Point{}, fmt.Errorf("ordinary cropped literal changed formatter run")
		}
	}
	p.projected, p.last, p.hasPlan = prepared, plan, true
	return prepared, extent, nil
}

func (s *scene) captionCropAdvance(font *titleFont, unit uint16) (float64, error) {
	if s == nil || s.w == nil {
		return 0, fmt.Errorf("ordinary char crop needs a scene owner")
	}
	if err := s.w.check(); err != nil {
		return 0, err
	}
	if !s.checkNativeGuard() {
		return 0, s.err
	}
	if font == nil || font.face.resource == nil {
		return 0, fmt.Errorf("ordinary char crop needs a retained bound face")
	}
	if unit == 0 || unit == '\n' || unit == '\r' || unit == '\t' || unit >= 0xD800 && unit <= 0xDFFF || unit == 0xFFFE || unit == 0xFFFF {
		return 0, fmt.Errorf("ordinary native char crop cannot bind source unit %04x", unit)
	}
	unit = uint16(deviceCaptionRune(rune(unit)))
	if width, ok := font.face.metricUnits[unit]; ok {
		return float64(width), nil
	}
	metric, err := s.boundFontCharMetric(&font.face, unit)
	if err != nil {
		return 0, err
	}
	if !metric.Present {
		return 0, fmt.Errorf("ordinary char crop has no admitted bound-face advance for %04x: glyph absent", unit)
	}
	width := float64(metric.Size.X)
	if math.IsNaN(width) || math.IsInf(width, 0) || width < math.MinInt32 || width > math.MaxInt32 {
		return 0, fmt.Errorf("ordinary char crop bound-face advance for %04x is outside finite signed coordinates: %g", unit, width)
	}
	return width, nil
}

func (s *scene) boundCharCrop(font *titleFont, units []uint16, available int) (caption.CharCrop, error) {
	return s.boundCaptionCrop(font, units, available, caption.CropMode{Dotted: true})
}
func (s *scene) boundCaptionCrop(font *titleFont, units []uint16, available int, mode caption.CropMode) (caption.CharCrop, error) {
	if available < math.MinInt32 || available > math.MaxInt32 {
		return caption.CharCrop{}, fmt.Errorf("caption crop width outside source coordinates")
	}
	advance := func(unit uint16) (float64, error) {
		return s.captionCropAdvance(font, unit)
	}
	return caption.CropSingleLine(units, int32(available), caption.CropMetrics{
		Pair: func(unit, next uint16) (float64, error) { return advance(unit) }, Single: advance,
	}, mode)
}

func croppedCaption(units []uint16, plan caption.CharCrop) string {
	return string(utf16.Decode(units[:plan.End])) + strings.Repeat(".", plan.Dots)
}
