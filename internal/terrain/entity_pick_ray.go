// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

func (h *Relief) CorrectEntityPickRay(eye, direction [3]float32, readWrap func(int) (bool, error)) ([3]float32, error) {
	if h == nil || h.recipe == nil || readWrap == nil {
		return eye, errors.New("entity pick lacks its actual Landscape/wrap receiver")
	}
	for axis := range eye {
		if !finite(eye[axis]) || !finite(direction[axis]) {
			return eye, errors.New("entity pick has nonfinite source ray words")
		}
	}
	if !finite(h.water) || direction[2] == 0 {
		return eye, errors.New("entity pick water-plane arithmetic exceeds finite source admission")
	}
	parameter := pc24.Div(pc24.Sub(float64(h.water), float64(eye[2])), float64(direction[2]))
	var products, crossing [3]float32
	for _, axis := range []int{2, 1, 0} {
		products[axis] = float32(pc24.Mul(float64(direction[axis]), parameter))
	}
	for axis := range crossing {
		crossing[axis] = float32(pc24.Add(float64(eye[axis]), float64(products[axis])))
		if !finite(crossing[axis]) {
			return eye, errors.New("entity pick water-plane crossing exceeds finite source admission")
		}
	}
	rectangle, err := h.cameraContour()
	if err != nil {
		return eye, err
	}
	for axis, bounds := range [][2]float32{{rectangle[0], rectangle[1]}, {rectangle[3], rectangle[2]}} {
		wrap, err := readWrap(axis)
		if err != nil {
			return eye, err
		}
		if !wrap {
			continue
		}
		if !finite(bounds[0]) || !finite(bounds[1]) || bounds[0] >= bounds[1] {
			return eye, errors.New("entity pick has an invalid actual contour interval")
		}
		extent := math.Abs(pc24.Sub(float64(bounds[1]), float64(bounds[0])))
		if crossing[axis] > bounds[1] {
			eye[axis] = float32(pc24.Sub(float64(eye[axis]), extent))
		} else if crossing[axis] < bounds[0] {
			eye[axis] = float32(pc24.Add(float64(eye[axis]), extent))
		}
		if !finite(eye[axis]) {
			return eye, errors.New("entity pick corrected eye exceeds finite source admission")
		}
	}
	return eye, nil
}
