// SPDX-License-Identifier: MIT
package terrain

import (
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
	"errors"
	"math"
)

func (h *Relief) WallTerrain(wrapX, wrapY bool, dirty func(x, y int) error) (presentation.WallPathSources, error) {
	if h == nil || h.width <= 0 || h.height <= 0 || !(h.size > 0) || dirty == nil {
		return presentation.WallPathSources{}, errors.New("Great Wall lacks a live terrain or dirty-plot receiver")
	}
	unwrap := func(p, ref [3]float32) ([3]float32, error) { return h.nearestImage(p, ref, [2]bool{wrapX, wrapY}) }
	return presentation.WallPathSources{
		PlotCorner: func(x, y int) ([3]float32, error) {
			p, _ := h.VertexOrigin(ArtPoint{X: x, Y: h.height - y})
			p[2] = 0
			var err error
			p[2], err = h.HeightAt(p, true)
			return p, err
		},
		Unwrap: unwrap,
		DirtyQuadrants: func(x, y int) error {
			for _, at := range [4]ArtPoint{{x, y}, {x - 1, y}, {x - 1, y - 1}, {x, y - 1}} {
				if wrapX {
					at.X = (at.X%h.width + h.width) % h.width
				}
				if wrapY {
					at.Y = (at.Y%h.height + h.height) % h.height
				}
				if at.X >= 0 && at.X < h.width && at.Y >= 0 && at.Y < h.height {
					if err := dirty(at.X, at.Y); err != nil {
						return err
					}
				}
			}
			return nil
		},
		ResampleZ: func(p [3]float32) (float32, error) {
			p, err := unwrap(p, [3]float32{})
			if err != nil {
				return 0, err
			}
			return h.HeightAt(p, true)
		},
	}, nil
}

func (h *Relief) nearestImage(p, ref [3]float32, wrap [2]bool) ([3]float32, error) {
	span := [2]float32{float32(h.width) * h.size, float32(h.height) * h.size}
	for axis, periodic := range wrap {
		if !periodic {
			continue
		}
		var err error
		p[axis], err = nearestPeriod(p[axis], ref[axis], span[axis])
		if err != nil {
			return [3]float32{}, err
		}
	}
	return p, nil
}

func nearestPeriod(value, reference, span float32) (float32, error) {
	quotient := pc24.Round(pc24.Round(float64(value)-float64(reference)) / float64(span))
	integral, fraction := math.Modf(quotient)
	if math.Abs(fraction) > .5 {
		integral += math.Copysign(1, fraction)
	}
	if math.IsNaN(integral) || integral < math.MinInt32 || integral > math.MaxInt32 {
		return 0, errors.New("invalid wrapped terrain period")
	}
	return float32(pc24.Round(float64(value) - pc24.Round(float64(span)*integral))), nil
}
