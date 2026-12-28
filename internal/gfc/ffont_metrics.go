package gfc

import (
	"errors"
	"fmt"

	"bonasusx5/internal/pc24"
)

const (
	ffontMetricU uint8 = 1 << iota
	ffontMetricV
	ffontMetricWidth
	ffontMetricUVWidth
	ffontMetricVertical
	ffontMetricSubtract
	ffontMetricAll = ffontMetricU | ffontMetricV | ffontMetricWidth | ffontMetricUVWidth | ffontMetricVertical | ffontMetricSubtract
)

type ffontGlyphMetric struct {
	u, v, width, uvWidth, vertical, subtract float32
	known                                    uint8
}

type ffontMetrics struct {
	raw                               []ffontGlyphMetric
	index                             map[uint16]int
	lineHeight, quadHeight            float32
	imageWidth, imageHeight           uint32
	imageWidthKnown, imageHeightKnown bool
	lineHeightKnown, quadHeightKnown  bool
}

func ffontTerminatedSpan(text []uint16) []uint16 {
	for i, unit := range text {
		if unit == 0 {
			return text[:i]
		}
	}
	return text
}

func (m *ffontMetrics) lookup(unit uint16) (*ffontGlyphMetric, bool) {
	i, ok := m.index[unit]
	if !ok {
		return nil, false
	}
	return &m.raw[i], true
}

func ffontAdd(a, b float64) float64 {
	if v, ok := pc24.QuietNaN(a, b); ok {
		return v
	}
	return pc24.Add(a, b)
}

func ffontSub(a, b float64) float64 {
	if v, ok := pc24.QuietNaN(a, b); ok {
		return v
	}
	return pc24.Sub(a, b)
}

func (m *ffontMetrics) measure(text []uint16, spacing float32, firstLine bool) (float32, error) {
	if m == nil || m.index == nil {
		return 0, errors.New("FFont metrics are not constructed")
	}
	text = ffontTerminatedSpan(text)
	var current, maximum float32
	for i := 0; i < len(text); i++ {
		if text[i] == '<' {
			tag, err := scanFFontTag(text[i:])
			if err != nil {
				return 0, err
			}
			i += tag.consumed
			if i >= len(text) {
				break
			}

		}
		unit := text[i]
		if unit == '\n' {
			if firstLine {
				return current, nil
			}
			if current > maximum {
				maximum = current
			}
			current = 0
			continue
		}
		glyph, found := m.lookup(unit)
		if !found && unit != ' ' {
			glyph, found = m.lookup(unit)
			if !found {
				glyph, found = m.lookup('?')
			}
		}
		if !found {
			return 0, fmt.Errorf("FFont U+%04X has no source metric or reached fallback", unit)
		}
		const required = ffontMetricWidth | ffontMetricSubtract
		if glyph.known&required != required {
			return 0, fmt.Errorf("FFont U+%04X reads unwritten metric words", unit)
		}
		value := ffontAdd(float64(glyph.width), float64(spacing))
		value = ffontSub(value, float64(glyph.subtract))
		current = float32(ffontAdd(value, float64(current)))
	}
	if current > maximum {
		maximum = current
	}
	return maximum, nil
}
