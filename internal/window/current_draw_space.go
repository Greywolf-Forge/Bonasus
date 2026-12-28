//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"image"
	"math"
)

type currentDrawSpaceKind uint8

const (
	currentDrawSpaceUnknown currentDrawSpaceKind = iota
	currentDrawSourceWorld
	currentDrawMap
)

type currentDrawSpace struct {
	kind   currentDrawSpaceKind
	extent image.Point
	plot   float32
	shift  vec3
}

func currentSourceDrawSpace() currentDrawSpace {
	return currentDrawSpace{kind: currentDrawSourceWorld}
}

func currentMapDrawSpace(extent image.Point, plot float32, shift vec3) currentDrawSpace {
	return currentDrawSpace{kind: currentDrawMap, extent: extent, plot: plot, shift: shift}
}

func (space currentDrawSpace) matrix(world [12]float64) ([12]float32, error) {
	var matrix [12]float32
	if space.kind != currentDrawSourceWorld && space.kind != currentDrawMap {
		return matrix, errors.New("CURRENT draw has no actual coordinate space")
	}
	mapped := space.kind == currentDrawMap
	values := currentSourceTransform(world)
	for index, value := range values {
		if mapped {
			value /= float64(space.plot)
			if index == 9 {
				value += float64(space.extent.X) / 2
			} else if index == 11 {
				value += float64(space.extent.Y) / 2
			}
		}
		if math.IsNaN(value) || math.IsInf(value, 0) || math.Abs(value) > math.MaxFloat32 {
			return matrix, errors.New("nonfinite CURRENT geometry transform")
		}
		matrix[index] = float32(value)
	}
	if mapped || space.shift != (vec3{}) {

		for index, value := range [3]float32{space.shift.X, space.shift.Y, space.shift.Z} {
			if value != 0 {
				matrix[9+index] += value
			}
			if math.IsNaN(float64(matrix[9+index])) || math.IsInf(float64(matrix[9+index]), 0) {
				return matrix, errors.New("nonfinite CURRENT camera-image translation")
			}
		}
	}
	return matrix, nil
}

func (space currentDrawSpace) textureFrame() currentTexturePositionFrame {

	frame, _ := space.checkedTextureFrame()
	return frame
}

func (space currentDrawSpace) checkedTextureFrame() (currentTexturePositionFrame, error) {
	switch space.kind {
	case currentDrawSourceWorld:

		m := [3][4]float64{{1, 0, 0, 0}, {0, 0, -1, 0}, {0, 1, 0, 0}}
		if space.shift != (vec3{}) {
			if space.shift.Y != 0 || !currentTextureFinite(float64(space.shift.X)) || !currentTextureFinite(float64(space.shift.Z)) {
				return currentTexturePositionFrame{}, errors.New("invalid source image translation")
			}
			m[0][3], m[1][3] = -float64(space.shift.X), float64(space.shift.Z)
		}
		return currentTexturePositionFrame{known: true, sourceFromInput: m}, nil
	case currentDrawMap:
		return currentModelMapTextureFrame(space.extent, space.plot,
			[12]float32{1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0},
			[3]float32{space.shift.X, space.shift.Y, space.shift.Z})
	}
	return currentTexturePositionFrame{}, errors.New("unknown CURRENT texture coordinate space")
}
