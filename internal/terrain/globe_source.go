// SPDX-License-Identifier: MIT
package terrain

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"errors"
	"math"
)

func (h *Relief) GlobeSource() (nap.GlobeLandscapeSource, error) {
	if h == nil || h.stride <= 17 || h.rows <= 17 || uint64(h.stride) > math.MaxUint32 || uint64(h.rows) > math.MaxUint32 || len(h.pixels) != h.stride*h.rows {
		return nap.GlobeLandscapeSource{}, errors.New("Globe requires retained full Info0 GameCell17 raster")
	}
	spacing := float32(pc24.Div(float64(h.size), 16))
	return nap.GlobeLandscapeSource{GridX: uint32(h.stride), GridY: uint32(h.rows), PlotSize: h.size, SpacingX: spacing, SpacingY: spacing, ZScale: h.zScale, Pixels: h.pixels}, nil
}
