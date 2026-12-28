//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/fxcontract"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
)

type unitFrameWaterFailure struct{ cause error }

func (e *unitFrameWaterFailure) Error() string { return "Unit frame water stopped: " + e.cause.Error() }
func (e *unitFrameWaterFailure) Unwrap() error { return e.cause }

func (h *services) publishWaterFrame(p gamecore.Provider, publication *presentation.UnitFramePublication) error {
	var diffuse *[3]float32
	if w := h.plots.water; w != nil && w.binding != nil && w.binding.plan.Capability == fxcontract.WaterColonization {
		light, err := h.currentSunCapture(p)
		if err != nil {
			return &unitFrameWaterFailure{err}
		}
		if light == nil {
			return &unitFrameWaterFailure{errors.New("projected water requires the current Sun")}
		}
		rgb, err := light.GlobalDiffuse()
		if err != nil {
			return &unitFrameWaterFailure{err}
		}
		diffuse = &[3]float32{rgb.X, rgb.Y, rgb.Z}
	}
	if err := h.plots.publishWater(p, publication); err != nil {
		return &unitFrameWaterFailure{err}
	}
	publication.WaterSunDiffuse = diffuse
	return nil
}
