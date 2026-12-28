// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

func CurrentContourTerrain(readRelief func() (*Relief, error), readWrap func(int) (bool, error)) nap.CurrentContourTerrain {
	read := func() (*Relief, error) {
		if readRelief == nil {
			return nil, errors.New("common contour lacks its current Landscape receiver")
		}
		h, err := readRelief()
		if err != nil {
			return nil, err
		}
		if h == nil {
			return nil, errors.New("common contour reached NULL Landscape")
		}
		return h, nil
	}
	return nap.CurrentContourTerrain{
		Extent: func() ([4]float32, error) {
			h, err := read()
			if err != nil {
				return [4]float32{}, err
			}
			return h.cameraContour()
		},
		Wrap:           readWrap,
		WrapCoordinate: currentContourPeriod,
		Height: func(point [3]float32) (nap.CurrentContourHeight, error) {
			h, err := read()
			if err != nil {
				return nap.CurrentContourHeight{}, err
			}

			water := h.WaterElevation()
			raw, err := h.AtWorld(point)
			return nap.CurrentContourHeight{Water: water, Height: raw.Z,
				Normal: raw.Normal, NormalWritten: raw.Inside}, err
		},
	}
}

func currentContourPeriod(axis int, rect [4]float32, reference, value float32) (float32, error) {
	a, b := 1, 0
	if axis == 1 {
		a, b = 2, 3
	} else if axis != 0 {
		return 0, errors.New("common contour period has no source axis")
	}
	span := math.Abs(pc24.Sub(float64(rect[a]), float64(rect[b])))
	period, err := cameraPeriodInteger(pc24.Div(pc24.Sub(float64(value), float64(reference)), span))
	if err != nil {
		return 0, err
	}
	span = math.Abs(pc24.Sub(float64(rect[a]), float64(rect[b])))
	return float32(pc24.Sub(float64(value), pc24.Mul(span, float64(period)))), nil
}
