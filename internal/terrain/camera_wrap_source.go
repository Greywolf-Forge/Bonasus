// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

func (h *Relief) CameraWrapEyeWithQueries(point [3]float32, readWrap func(int) (bool, error)) ([3]float32, error) {
	out := point
	rect, err := h.cameraContour()
	if err != nil {
		return point, err
	}
	if readWrap == nil {
		return point, errors.New("camera wrapping has no SDK query")
	}
	for axis, ends := range [][2]float32{{rect[0], rect[1]}, {rect[3], rect[2]}} {
		wrap, err := readWrap(axis)
		if err != nil {
			return point, err
		}
		if !wrap {
			continue
		}
		if out[axis] < ends[0] {
			out[axis] = float32(pc24.Add(float64(out[axis]), math.Abs(pc24.Sub(float64(ends[1]), float64(ends[0])))))
		}
		if out[axis] > ends[1] {
			out[axis] = float32(pc24.Sub(float64(out[axis]), math.Abs(pc24.Sub(float64(ends[1]), float64(ends[0])))))
		}
	}
	return out, nil
}
