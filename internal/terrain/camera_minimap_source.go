// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

func (h *Relief) CameraMinimapPointWithQueries(point, reference [3]float32, readCrop func() ([4]float32, error), readWrap func(int) (bool, error)) ([3]float32, error) {
	return h.ObserveCameraMinimapPoint(point, reference, readCrop, readWrap, nil)
}

func (h *Relief) ObserveCameraMinimapPoint(point, reference [3]float32, readCrop func() ([4]float32, error), readWrap func(int) (bool, error), limits *presentation.ScrollLimits) ([3]float32, error) {
	rect, err := h.cameraContour()
	if err != nil {
		return point, err
	}
	out, prior := point, reference
	if readCrop == nil {
		return out, errors.New("minimap camera crop is missing")
	}
	crop, err := readCrop()
	if err != nil {
		return out, err
	}

	low := [2]float32{cameraCropBound(rect[0], rect[1], crop[0]), 0}
	high := [2]float32{cameraCropBound(rect[0], rect[1], crop[1]), 0}
	low[1] = cameraCropBound(rect[2], rect[3], crop[2])
	high[1] = cameraCropBound(rect[2], rect[3], crop[3])
	center := [2]float32{
		float32(pc24.Mul(pc24.Add(float64(high[0]), float64(low[0])), .5)),
		float32(pc24.Mul(pc24.Add(float64(high[1]), float64(low[1])), .5)),
	}
	if readWrap == nil {
		return out, errors.New("minimap camera has no SDK wrap query")
	}
	var bounded [2]bool
	for axis := 0; axis < 2; axis++ {
		wrap, err := readWrap(axis)
		if err != nil {
			return out, err
		}
		bounded[axis] = !wrap
		if wrap {

			fresh, err := readCrop()
			if err != nil {
				return out, err
			}
			a, b := fresh[1], fresh[0]
			if axis == 1 {
				a, b = fresh[2], fresh[3]
			}
			width := math.Abs(pc24.Sub(float64(a), float64(b)))

			bounded[axis] = math.IsNaN(width) || width < 1
		}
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
		period, err := cameraPeriodInteger(pc24.Div(pc24.Sub(float64(center[axis]), float64(out[axis])), float64(span)))
		if err != nil {
			return out, err
		}
		shift := pc24.Mul(float64(period), float64(span))
		prior[axis] = float32(pc24.Add(float64(prior[axis]), shift))
		out[axis] = float32(pc24.Add(shift, float64(out[axis])))
	}
	cropBounds := presentation.ScrollLimits{Low: low, High: high, Bounded: bounded}
	if limits != nil {
		*limits = cropBounds
	}
	return cropBounds.Constrain(out, prior), nil
}

func cameraCropBound(first, last, requested float32) float32 {
	return float32(pc24.Add(
		pc24.Mul(pc24.Sub(1, float64(requested)), float64(first)),
		pc24.Mul(float64(requested), float64(last)),
	))
}
