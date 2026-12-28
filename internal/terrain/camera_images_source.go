// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"
	"fmt"
	"image"
	"math"

	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

func (h *Relief) CameraImagesWithQueries(frame presentation.WorldFrame, target [2]float32, readWrap func(int) (bool, error)) ([]CameraImage, error) {
	rect, err := h.cameraContour()
	if err != nil {
		return nil, err
	}

	eye := [2]float32{float32(frame.Eye[0]), float32(frame.Eye[1])}
	if readWrap == nil {
		return nil, errors.New("spatial camera has no reached map wrap receiver")
	}

	normalizeY, err := readWrap(1)
	if err != nil {
		return nil, err
	}
	normalizeX, err := readWrap(0)
	if err != nil {
		return nil, err
	}
	base, _, err := cameraImageBase(rect, eye, target, normalizeX, normalizeY)
	if err != nil {
		return nil, err
	}

	span := [2]float32{
		float32(math.Abs(pc24.Sub(float64(rect[1]), float64(rect[0])))),
		float32(math.Abs(pc24.Sub(float64(rect[2]), float64(rect[3])))),
	}
	bothX, err := readWrap(0)
	if err != nil {
		return nil, err
	}
	var loopX, loopY bool
	if bothX {
		loopY, err = readWrap(1)
		if err != nil {
			return nil, err
		}
		loopX = loopY
	}
	if !loopX {

		loopX, err = readWrap(0)
		if err != nil {
			return nil, err
		}
		if !loopX {
			loopY, err = readWrap(1)
			if err != nil {
				return nil, err
			}
		}
	}
	var radius [2]int
	if loopX {
		radius[0] = 1
	}
	if loopY {
		radius[1] = 1
	}
	images := make([]CameraImage, 0, (2*radius[0]+1)*(2*radius[1]+1))
	for x := -radius[0]; x <= radius[0]; x++ {
		for y := -radius[1]; y <= radius[1]; y++ {
			xy := base
			for axis, period := range [2]int{x, y} {
				if radius[axis] != 0 {
					xy[axis] = float32(pc24.Add(pc24.Mul(float64(period), float64(span[axis])), float64(base[axis])))
				}
			}

			if !finite(xy[0]) || !finite(xy[1]) {
				return images, fmt.Errorf("spatial camera image (%d,%d) exceeds finite binary32 admission", x, y)
			}
			query := frame
			query.Eye[0], query.Eye[1] = float64(xy[0]), float64(xy[1])
			images = append(images, CameraImage{Slot: image.Pt(x, y), Frame: query})
		}
	}
	return images, nil
}

func cameraImageBase(rect [4]float32, eye, target [2]float32, wrapX, wrapY bool) (base, normalized [2]float32, err error) {
	normalized = target
	if wrapX {
		normalized[0], err = cameraTargetPeriod(target[0], math.Abs(pc24.Sub(float64(rect[1]), float64(rect[0]))))
		if err != nil {
			return
		}
	}
	if wrapY {
		normalized[1], err = cameraTargetPeriod(target[1], math.Abs(pc24.Sub(float64(rect[2]), float64(rect[3]))))
		if err != nil {
			return
		}
	}

	deltaX := float32(pc24.Sub(float64(normalized[0]), float64(target[0])))
	deltaY := float32(pc24.Sub(float64(normalized[1]), float64(target[1])))
	base[0] = float32(pc24.Add(float64(deltaX), float64(eye[0])))
	base[1] = float32(pc24.Add(float64(eye[1]), float64(deltaY)))
	return
}

func (h *Relief) cameraContour() ([4]float32, error) {
	if h == nil {
		return [4]float32{}, errors.New("spatial camera lacks its Landscape")
	}
	var extent [2]float64
	for axis, count := range [2]int{h.stride, h.rows} {
		if count < 0 || uint64(count) > uint64(^uint32(0)) {
			return [4]float32{}, errors.New("Landscape raster count exceeds source uint32 ABI")
		}
		value := float64(int32(uint32(count)))
		if int32(uint32(count)) < 0 {
			value = pc24.Add(value, 4294967296)
		}
		spacing := float64(h.size / 16)
		extent[axis] = pc24.Sub(pc24.Mul(pc24.Sub(value, 1), spacing), float64(h.size))
	}
	return [4]float32{
		float32(pc24.Mul(extent[0], -.5)), float32(pc24.Mul(extent[0], .5)),
		float32(pc24.Mul(.5, extent[1])), float32(pc24.Mul(extent[1], -.5)),
	}, nil
}

func cameraTargetPeriod(value float32, span float64) (float32, error) {
	period, err := cameraPeriodInteger(pc24.Div(pc24.Sub(float64(value), 0), span))
	if err != nil {
		return 0, err
	}
	return float32(pc24.Sub(float64(value), pc24.Mul(span, float64(period)))), nil
}

func cameraPeriodInteger(quotient float64) (int32, error) {
	integral, fraction := math.Modf(quotient)
	if fraction >= 0 {
		if fraction > .5 {
			integral = pc24.Add(integral, 1)
		}
	} else if fraction < -.5 {
		integral = pc24.Sub(integral, 1)
	}
	if math.IsNaN(integral) || integral < -0x1p63 || integral >= 0x1p63 {
		return 0, errors.New("spatial camera period exceeds finite source FISTP int64 admission")
	}
	return int32(int64(integral)), nil
}
