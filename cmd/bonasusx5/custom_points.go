//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"strconv"
	"strings"

	"bonasusx5/internal/session"
	"bonasusx5/internal/window"
)

func pointsSettings(s session.GameSetup) session.AdvancedSettings {
	return session.AdvancedSettings{World: s.World, Era: s.Era, Speed: s.Speed}
}

func advancedInput(value string) int32 {
	text := strings.TrimLeft(value, " \t\n\r\v\f")
	sign := int32(1)
	if strings.HasPrefix(text, "-") {
		sign = -1
		text = text[1:]
	} else if strings.HasPrefix(text, "+") {
		text = text[1:]
	}
	var n int32
	for _, v := range []byte(text) {
		if v < '0' || v > '9' {
			break
		}
		n = n*10 + int32(v-'0')
	}
	return n * sign
}

func (v *customPreview) pointsEdit(s *session.GameSetup, checkbox int) (*window.ChoiceEdit, error) {
	m := &v.Setup
	if v.defaults == nil {
		v.defaults = map[session.AdvancedSettings]int32{m.AdvancedAxes: m.AdvancedDefault}
	}
	chosen := pointsSettings(*s)
	value, known := v.defaults[chosen]
	if s.AdvancedStartPoints != nil {
		value = *s.AdvancedStartPoints
	} else if !known {
		var err error
		if value, err = v.points(chosen); err != nil {
			return nil, err
		}
		v.defaults[chosen] = value
	}
	return &window.ChoiceEdit{Label: m.AdvancedLabel, Value: strconv.FormatInt(int64(value), 10), MaxUTF16: 6, Check: checkbox, Commit: func(raw string) string {
		points := advancedInput(raw)
		s.AdvancedStartPoints = &points
		return strconv.FormatInt(int64(points), 10)
	}}, nil
}
