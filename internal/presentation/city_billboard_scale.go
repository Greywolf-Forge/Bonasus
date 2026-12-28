// SPDX-License-Identifier: MIT
package presentation

import (
	"fmt"
	"strconv"
	"strings"
)

type CityBarStyle struct {
	TexturePercent int32
	FontKey        string
	Model          float32
	Text           [4]float32
}

func (s *EngineSettings) CityBarStyle() (CityBarStyle, error) {
	style := CityBarStyle{TexturePercent: 100, Model: 2, Text: [4]float32{.8, 1.4, .8, .9}}
	if s == nil {
		return style, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	percent := func(key, value string) (int32, error) {
		v, err := strconv.ParseInt(value, 10, 32)
		if err != nil || v <= 0 {
			return 0, fmt.Errorf("invalid %s percentage %q", key, value)
		}
		return int32(v), nil
	}
	const width = "CityBillboardWidth"
	if value, ok := s.values[width]; ok {
		fields := strings.Fields(value)
		if len(fields) < 2 || len(fields) > 3 {
			return CityBarStyle{}, fmt.Errorf("invalid %s %q", width, value)
		}
		tex, err := percent(width, fields[0])
		if err != nil {
			return CityBarStyle{}, err
		}
		model, err := percent(width, fields[1])
		if err != nil {
			return CityBarStyle{}, err
		}
		style.TexturePercent = tex
		style.Model = float32(2 * float64(model) / 100)
		if len(fields) == 3 {
			style.FontKey = fields[2]
		}
	}

	for _, row := range [...]struct {
		key    string
		marker int
		base   float64
	}{
		{"BillboardTextScale", CityNameMarker, .8},
		{"BillboardSizeScale", CityPopulationMarker, 1.4},
		{"BillboardIconScale", CityIconsMarker, .9},
	} {
		if value, ok := s.values[row.key]; ok {
			v, err := percent(row.key, value)
			if err != nil {
				return CityBarStyle{}, err
			}
			style.Text[row.marker] = float32(row.base * 100 / float64(v))
		}
	}
	style.Text[CityProductionMarker] = style.Text[CityNameMarker]
	return style, nil
}

func (b *CityBillboard) RootScale() float32 {
	if b.ModelScale == 0 {
		return 2
	}
	return b.ModelScale
}
