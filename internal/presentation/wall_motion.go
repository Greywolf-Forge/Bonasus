// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

const (
	WallStationary uint32 = iota
	WallSinking
	WallRising
	WallRetired
)

type WallMotion struct {
	Phase  uint32
	Height float32
}

func (m *WallMotion) Advance(engineDelta float32) (bool, error) {
	switch m.Phase {
	case WallStationary, WallRetired:
		return false, nil
	case WallSinking, WallRising:
	default:
		return false, errors.New("unknown Great Wall motion phase")
	}
	dz := pc24.Round(float64(engineDelta) * 10)
	next := pc24.Round(float64(m.Height) - dz)
	rising := m.Phase == WallRising
	if rising {
		next = pc24.Round(dz + float64(m.Height))
	}
	height := float32(next)
	if math.IsInf(float64(height), 0) || math.IsNaN(float64(height)) {
		return false, errors.New("nonfinite Great Wall motion")
	}
	if rising && next >= 0 {
		m.Phase, m.Height = WallStationary, 0
	} else {
		m.Height = height
		if !rising && next <= -40 {
			m.Phase = WallRetired
		}
	}
	return true, nil
}
