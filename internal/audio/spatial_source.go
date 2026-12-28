// SPDX-License-Identifier: MIT
package audio

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

type SpatialMap struct {
	Width, Height int32
	WrapX, WrapY  bool
	PlotSize      float32
}

func (m SpatialMap) validate() error {
	if !isFiniteSpatial(m.PlotSize) || m.PlotSize <= 0 || m.WrapX && m.Width <= 0 || m.WrapY && m.Height <= 0 {
		return errors.New("unavailable actual spatial map context")
	}
	return nil
}

func isFiniteSpatial(x float32) bool { return !math.IsNaN(float64(x)) && !math.IsInf(float64(x), 0) }

func sourceDelta(source, reference [3]float32, m SpatialMap) ([3]float32, error) {
	var delta [3]float32
	if err := m.validate(); err != nil {
		return delta, err
	}
	for axis := range delta {
		if !isFiniteSpatial(source[axis]) || !isFiniteSpatial(reference[axis]) {
			return delta, errors.New("nonfinite source/listener coordinate")
		}
		delta[axis] = float32(pc24.Sub(float64(source[axis]), float64(reference[axis])))
		var cells int32
		if axis == 0 && m.WrapX {
			cells = m.Width
		} else if axis == 1 && m.WrapY {
			cells = m.Height
		}
		if cells == 0 {
			continue
		}
		span := pc24.Mul(float64(m.PlotSize), float64(float32(cells)))
		d := float64(delta[axis])
		twice := pc24.Add(d, d)
		if twice > span {
			delta[axis] = float32(pc24.Sub(d, span))
		} else if twice < -span {
			delta[axis] = float32(pc24.Add(d, span))
		}
	}
	return delta, nil
}

func entitySoundRange(source, focus [3]float32, m SpatialMap) (bool, float32, error) {
	d, err := sourceDelta(source, focus, m)
	if err != nil {
		return false, 0, err
	}
	x, y, z := float64(d[0]), float64(d[1]), float64(d[2])
	squared := pc24.Add(pc24.Add(pc24.Mul(z, z), pc24.Mul(y, y)), pc24.Mul(x, x))
	distance := float32(pc24.Sqrt(squared))
	limit := pc24.Mul(float64(m.PlotSize), 2.5)
	return limit >= float64(distance), distance, nil
}

func wrapSource(source [3]float32, pose ListenerPose) ([3]float32, error) {
	if pose.Width < math.MinInt32 || pose.Width > math.MaxInt32 || pose.Height < math.MinInt32 || pose.Height > math.MaxInt32 {
		return source, errors.New("spatial dimensions exceed their actual signed SDK ABI")
	}
	m := SpatialMap{Width: int32(pose.Width), Height: int32(pose.Height), WrapX: pose.WrapX, WrapY: pose.WrapY, PlotSize: pose.PlotSize}
	delta, err := sourceDelta(source, pose.Eye, m)
	if err != nil {
		return source, err
	}
	for axis, eye := range pose.Eye {
		source[axis] = float32(pc24.Add(float64(delta[axis]), float64(eye)))
		if !isFiniteSpatial(source[axis]) {
			return source, errors.New("spatial placement outside float32")
		}
	}
	return source, nil
}
