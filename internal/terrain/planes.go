// SPDX-License-Identifier: MIT
package terrain

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"bonasusx5/internal/pc24"
)

type PlaneFog int32

const (
	PlaneClear PlaneFog = iota
	PlaneParallel
	PlaneProjected
)

type PlaneInfo struct {
	Visible, Ground      bool
	Texture              string
	Z, Alpha, CloseAlpha float32
	Scaling, Scroll      [2]float32
	Fog                  PlaneFog
}

type PlaneSet struct{ layers []TerrainPlane }

type TerrainPlane struct {
	PlaneInfo
	Index, Rank, Class int
	Bounds             [4]float32
	UVScale            [2]float32
}

func NewPlaneSet(rows []PlaneInfo) (*PlaneSet, error) {
	var layers []TerrainPlane
	for i, row := range rows {
		if !finite(row.Z) {
			return nil, fmt.Errorf("terrain plane %d has a nonfinite height", i)
		}
		if !row.Visible {
			continue
		}
		if row.Texture == "" || row.Fog < PlaneClear || row.Fog > PlaneProjected ||
			!finite(row.Alpha) || row.Alpha < 0 || row.Alpha > 1 ||
			!finite(row.CloseAlpha) || row.CloseAlpha < 0 || row.CloseAlpha > 1 {
			return nil, fmt.Errorf("invalid terrain plane %d material", i)
		}
		for axis, scale := range row.Scaling {
			if !finite(scale) || scale == 0 || !finite(row.Scroll[axis]) {
				return nil, fmt.Errorf("invalid terrain plane %d texture axis %d", i, axis)
			}
		}

		rank := 1
		for _, other := range rows {
			if other.Z > row.Z {
				rank++
			}
		}
		layers = append(layers, TerrainPlane{PlaneInfo: row, Index: i, Rank: rank})
	}
	if len(layers) == 0 {
		return nil, nil
	}
	return &PlaneSet{layers: layers}, nil
}

func (s *Surface) WithTerrainPlanes(planes *PlaneSet) *Surface {
	if planes == s.planes || s.captureBase {
		return s
	}
	v := *s
	v.planes = planes
	return &v
}

func (s *Surface) SameTerrainPlanes(other *Surface) bool {
	if s == nil || other == nil || s.planes == nil || other.planes == nil {
		return (s == nil || s.planes == nil) && (other == nil || other.planes == nil)
	}
	if s.planes != other.planes || s.relief != other.relief || s.fog == nil || other.fog == nil {
		return false
	}
	x, y := s.fog.Wrapping()
	u, v := other.fog.Wrapping()
	return x == u && y == v
}

func (s *Surface) TerrainPlanes() ([]TerrainPlane, error) {
	if s.planes == nil || s.captureBase {
		return nil, nil
	}
	if s.relief == nil || s.fog == nil {
		return nil, errors.New("terrain planes need landscape relief and visibility")
	}
	bounds, err := s.relief.cameraContour()
	if err != nil {
		return nil, err
	}
	reference, err := s.relief.HeightAt([3]float32{}, true)
	if err != nil {
		return nil, err
	}
	wx, wy := s.fog.Wrapping()
	layers := slices.Clone(s.planes.layers)
	for i := range layers {
		if err := layers[i].prepare(bounds, [2]bool{wx, wy}, reference); err != nil {
			return nil, fmt.Errorf("terrain plane %d: %w", layers[i].Index, err)
		}
	}
	slices.SortStableFunc(layers, func(a, b TerrainPlane) int {
		if d := cmp.Compare(a.Class, b.Class); d != 0 {
			return d
		}
		return cmp.Compare(a.Rank, b.Rank)
	})
	return layers, nil
}

func (p *TerrainPlane) prepare(bounds [4]float32, wrap [2]bool, reference float32) error {

	switch {
	case p.Ground:
		p.Class = 10
	case p.Z < reference:
		p.Class = 0
	default:
		p.Class = 31
	}
	p.Bounds = bounds
	for axis, wrapped := range wrap {
		j := axis * 2
		span := bounds[j+1] - bounds[j]
		if span < 0 {
			span = -span
		}
		if span == 0 || !finite(span) {
			return errors.New("invalid terrain plane domain")
		}

		repetitions, err := cameraPeriodInteger(pc24.Div(float64(span), float64(p.Scaling[axis])))
		if err != nil {
			return err
		}
		p.UVScale[axis] = float32(repetitions) / span
		if !wrapped {
			p.Bounds[j] *= 2
			p.Bounds[j+1] *= 2
		}
	}
	return nil
}

func (p TerrainPlane) Frame(seconds, eyeZ float32) (offset [2]float32, alpha float32, err error) {
	t := seconds + float32(1234.5677490234375)
	for axis, rate := range p.Scroll {
		offset[axis] = -rate * t
		if !finite(offset[axis]) {
			return offset, 0, errors.New("nonfinite terrain plane texture offset")
		}
	}
	alpha = p.Alpha
	if p.Alpha != p.CloseAlpha {
		w := min(max((eyeZ-p.Z-400)*float32(.00125), 0), 1)
		alpha = float32((1-w)*p.CloseAlpha) + float32(w*p.Alpha)
		if !finite(alpha) {
			return offset, 0, errors.New("nonfinite terrain plane fade")
		}
	}
	return offset, alpha, nil
}
