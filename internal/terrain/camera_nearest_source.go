// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

func (h *Relief) CameraNearestPointWithQueries(point [3]float32, readCurrent func() ([3]float32, error), readWrap func(int) (bool, error)) ([3]float32, error) {
	rect, err := h.cameraContour()
	if err != nil {
		return point, err
	}
	out := point
	if readCurrent == nil {
		return out, errors.New("nearest image query requires the current camera target")
	}
	current, err := readCurrent()
	if err != nil {
		return out, err
	}
	if readWrap == nil {
		return out, errors.New("nearest image has no SDK wrap query")
	}
	for axis, ends := range [][2]float32{{rect[0], rect[1]}, {rect[3], rect[2]}} {
		wrap, err := readWrap(axis)
		if err != nil {
			return out, err
		}
		if !wrap {
			continue
		}
		span := float32(math.Abs(pc24.Sub(float64(ends[1]), float64(ends[0]))))
		value, err := cameraNearestPeriod(out[axis], current[axis], span)
		if err != nil {
			return out, err
		}
		out[axis] = value
	}
	return out, nil
}

func cameraNearestPeriod(value, reference, span float32) (float32, error) {
	period, err := cameraPeriodInteger(pc24.Div(pc24.Sub(float64(reference), float64(value)), float64(span)))
	if err != nil {
		return value, err
	}

	return float32(pc24.Add(float64(value), pc24.Mul(float64(period), float64(span)))), nil
}
