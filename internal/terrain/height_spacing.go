// SPDX-License-Identifier: MIT
package terrain

import (
	"bonasusx5/internal/pc24"
	"errors"
)

func (h *Relief) Info0RasterSpacing() [2]float32 {
	spacing := float32(pc24.Div(float64(h.size), 16))
	return [2]float32{spacing, spacing}
}

func (h *Relief) Info0RasterWidth() (uint32, error) {
	if h == nil || h.stride < 0 || uint64(h.stride) > uint64(^uint32(0)) {
		return 0, errors.New("Info0 raster width is outside its physical uint32 word")
	}
	return uint32(h.stride), nil
}
