// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

func (m *detailManager) globeCameraDistance(frame presentation.WorldFrame, minimum func() (float32, error)) (float32, error) {
	if m == nil || m.retired {
		return 0, errors.New("detail distance has no active camera limit")
	}
	current := frame.Current.Zoom
	if !current.Known {
		return 0, errors.New("camera detail distance has no applied Camera+16C")
	}
	return m.globeCameraDistanceAt(current.Value, minimum)
}

func (m *detailManager) globeCameraDistanceAt(zoom float32, minimum func() (float32, error)) (float32, error) {
	if m == nil || m.retired {
		return 0, errors.New("detail distance has no active camera limit")
	}
	absolute := float32(math.Abs(float64(zoom)))
	sign := float64(0)
	if zoom < 0 {
		sign = -1
	} else if zoom > 0 {
		sign = 1
	}
	powered := math.Pow(float64(absolute), 2)
	maximum := m.cameraMaximum
	q := float32(pc24.Mul(powered, sign))
	if minimum == nil {
		return 0, errors.New("camera detail distance has no SDK minimum provider")
	}
	low, err := minimum()
	if err != nil {
		return 0, err
	}

	near := pc24.Mul(pc24.Sub(1, float64(q)), float64(low))
	far := pc24.Mul(float64(maximum), float64(q))
	return float32(pc24.Add(near, far)), nil
}
