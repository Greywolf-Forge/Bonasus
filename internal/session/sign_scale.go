// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"slices"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type signScale struct {
	plate, text, fit float32
}

func signSizing(s *presentation.EngineSettings) (signScale, error) {
	v := [2]int32{100, 100}
	if _, err := s.Integers("SignScale", v[:]); err != nil {
		return signScale{}, err
	}
	if v[0] <= 0 || v[1] <= 0 {
		return signScale{}, errors.New("SignScale percentages must be positive")
	}
	b, g := float64(v[0])/100, float64(v[1])/100
	return signScale{float32(2.5 * b), float32(.7 / g), float32(180 * g)}, nil
}

type signCaptionMeasure func(text []uint16, firstLine bool) (float32, error)

func signCaptionCString(text []uint16) []uint16 {
	if zero := slices.Index(text, uint16(0)); zero >= 0 {
		text = text[:zero]
	}
	return slices.Clone(text)
}

func trimSignDisplayCaption(text []uint16, fit float32, measure signCaptionMeasure) ([]uint16, error) {
	count := 1
	for {
		prefix := slices.Clone(text[:min(count, len(text))])
		if measure == nil {
			return nil, &nap.UnsupportedCurrent{
				Operation: "map sign: font measurement is unavailable",
			}
		}
		width, err := measure(prefix, false)
		if err != nil {
			return nil, err
		}

		if width >= fit {
			count--
			break
		}
		if count >= len(text) {
			break
		}
		count++
	}
	return signCaptionCString(text[:min(count, len(text))]), nil
}
