//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"fmt"
	"strconv"
	"strings"

	"bonasusx5/internal/presentation"
)

type contactScale struct {
	x, y float32
	icon int32
}

func readContactScale(settings *presentation.EngineSettings) (contactScale, error) {
	const name = "DiplomacyScreenScale"
	value, ok := settings.Text(name)
	if !ok {
		return contactScale{1, 1, 20}, nil
	}
	fields := strings.Fields(value)
	if len(fields) == 3 {
		x, ex := strconv.ParseFloat(fields[0], 32)
		y, ey := strconv.ParseFloat(fields[1], 32)
		i, ei := strconv.ParseInt(fields[2], 10, 32)
		s := contactScale{float32(x), float32(y), int32(i)}

		if ex == nil && ey == nil && ei == nil && s.x >= s.y && s.y >= 1 &&
			s.x*7 < 127.5 && s.y*61 < 127.5 && s.icon > 0 && s.icon <= s.vertical(43) {
			return s, nil
		}
	}
	return contactScale{}, fmt.Errorf("invalid %s %q", name, value)
}

func (s contactScale) horizontal(px float32) int32 { return int32(float32(s.x*px) + .5) }
func (s contactScale) vertical(px float32) int32   { return int32(float32(s.y*px) + .5) }
