//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/nap"
)

type plotGraphicsProcessFields struct {
	plotTileHeight  float32
	layoutDebug     uint8
	cityLayoutDebug uint8
	cityPointsDebug uint8
}

func newPlotGraphicsProcessFields() *plotGraphicsProcessFields {
	return &plotGraphicsProcessFields{plotTileHeight: -1, layoutDebug: 0, cityLayoutDebug: 0, cityPointsDebug: 0}
}

func (s *plotGraphicsProcessFields) placePlotTile(point [3]float32, water func() float32, ground func([3]float32, bool) (float32, error)) ([3]float32, error) {
	if s == nil {
		return point, errors.New("missing PlotTile process fields")
	}
	if s.plotTileHeight < 0 {
		surface := water()
		z, err := ground(point, false)
		if err != nil {
			return point, err
		}
		if !finitePlotTileHeight(surface) || !finitePlotTileHeight(z) {
			return point, errors.New("nonfinite PlotTile height")
		}
		if z < surface {
			z = surface
		}
		s.plotTileHeight = z
	}
	point[2] = s.plotTileHeight
	return point, nil
}
func finitePlotTileHeight(v float32) bool { return v >= -math.MaxFloat32 && v <= math.MaxFloat32 }

func (b *entityBinding) choosePlotRandomWord(fields *plotGraphicsProcessFields, stream *graphicscrt.Stream, position func() (int, int, error)) (err error) {
	if b != nil && b.plotFailure != nil {
		return b.plotFailure
	}
	if b == nil || b.Kind != PlotParentEntity || b.Removed {
		return errors.New("Plot layout random word has no live Parent")
	}
	defer func() {
		if b.plotFailure != nil {
			err = b.plotFailure
		} else if err != nil {
			b.plotFailure = err
		}
	}()
	if fields == nil || stream == nil {
		return errors.New("Plot layout has no actual process fields and graphics CRT")
	}
	if fields.layoutDebug != 0 {
		cursor, known := stream.Begin()
		if !known {
			return &nap.UnsupportedCurrent{Operation: "Plot Debug LSystem Layout reached an unobserved graphics CRT state"}
		}
		word := cursor.Draw()
		if !cursor.Commit() {
			return errors.New("Plot layout lost its borrowed graphics CRT position")
		}
		b.plotRandomWord = uint32(word)
		return nil
	}
	if position == nil {
		return errors.New("Plot layout coordinate seed has no actual SDK position receiver")
	}
	x, y, err := position()
	if b.plotFailure != nil {
		return b.plotFailure
	}
	if err != nil {
		return err
	}
	b.plotRandomWord = uint32(stream.First(graphicscrt.Coordinate(x, y))) % 32767
	return nil
}
