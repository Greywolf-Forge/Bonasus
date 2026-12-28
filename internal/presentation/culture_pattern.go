// SPDX-License-Identifier: MIT
package presentation

import (
	"fmt"
	"strconv"
	"strings"
)

type CultureBorderSettings struct {
	palette, pattern string
	supplied         bool
}

func (s *EngineSettings) CultureBorders() (out CultureBorderSettings) {
	if s == nil {
		return out
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out.pattern, out.supplied = s.values["CultureBorderPattern"]
	if out.supplied {
		out.palette = s.values["CultureBorderPalette"]
	}
	return out
}

type CultureStyle int

const (
	CultureDots CultureStyle = iota
	CultureBand
	CultureStripes
	CultureDashes
)

type CulturePattern struct {
	Style                                             CultureStyle
	Frequency, Fraction, Threshold, Transition, Blend float32
	secondary                                         map[uint32][3]float32
}

func (s CultureBorderSettings) Decode() (*CulturePattern, error) {
	if !s.supplied {
		return nil, nil
	}
	fields := strings.Fields(s.pattern)
	if len(fields) != 7 || (fields[0] != "0" && fields[0] != "1") {
		return nil, fmt.Errorf("invalid CultureBorderPattern %q", s.pattern)
	}
	style, err := strconv.Atoi(fields[1])
	if err != nil || style < int(CultureDots) || style > int(CultureDashes) {
		return nil, fmt.Errorf("invalid culture style %q", fields[1])
	}
	var controls [5]float32
	if err := settingFloats("culture", controls[:], fields[2:]); err != nil {
		return nil, err
	}
	if fields[0] == "0" {
		return nil, nil
	}
	p := &CulturePattern{Style: CultureStyle(style), Frequency: controls[0], Fraction: controls[1],
		Threshold: controls[2], Transition: max(.01, controls[3]), Blend: controls[4], secondary: make(map[uint32][3]float32)}

	for row := range strings.Lines(s.palette) {
		fields := strings.Fields(row)
		if len(fields) != 4 {
			return nil, fmt.Errorf("invalid culture palette row %q", row)
		}
		key, err := strconv.ParseUint(fields[0], 10, 24)
		if err != nil {
			return nil, fmt.Errorf("invalid primary RGB %q", fields[0])
		}
		if _, exists := p.secondary[uint32(key)]; exists {
			return nil, fmt.Errorf("duplicate culture palette key %06x", key)
		}
		var rgb [3]float32
		if err := settingFloats("culture", rgb[:], fields[1:]); err != nil {
			return nil, err
		}
		p.secondary[uint32(key)] = rgb
	}
	return p, nil
}

func (p *CulturePattern) Secondary(primary [4]float32) ([3]float32, float32) {
	var key uint32
	for _, v := range primary[:3] {
		key = key<<8 | uint32(min(float32(1), max(0, v))*255+.5)
	}
	rgb, ok := p.secondary[key]
	if !ok {
		rgb = [3]float32(primary[:3])
	}
	return rgb, float32((key * 2654435761) >> 31)
}
