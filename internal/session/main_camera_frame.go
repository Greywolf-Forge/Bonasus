//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

func (h *services) advanceMainCameraFrame(p gamecore.Provider, originalDelta float32) error {
	control := h.mainCamera
	if control == nil {
		if h.mainCameraPending != nil || h.mainCameraFailure != nil {
			return &nap.UnsupportedCurrent{Operation: "camera frame was interrupted"}
		}
		return nil
	}
	check := func() error {
		owner, err := postMenuOwner(p)
		if err != nil {
			return err
		}
		if owner != h || h.mainCamera != control {
			return errors.New("camera frame lost its SDK session")
		}
		return control.MainCameraControlReady()
	}
	startup, err := h.mainCameraInterpolationCalls(p, control)
	if err != nil {
		return err
	}
	suffix, err := h.mainCameraFrameSuffixCalls(p, control)
	if err != nil {
		return err
	}
	step := h.unitFrame.takeScrollStep(control)
	return control.AdvanceMainCameraFrame(originalDelta, presentation.MainCameraFrameCalls{
		KeepFitOnViewChange: h.engineSettings.Int("CameraMaxDistanceFlip", 0) != 0,
		ScrollStep:          step.seconds,
		Lens:                step.lens,
		Startup:             startup,
		FlightTerrain: func(point [3]float32) (float32, float32, error) {
			relief, ok := h.landscape.(*terrain.Relief)
			if !ok || relief == nil {
				return 0, 0, errors.New("flight requires terrain relief")
			}
			height, err := relief.HeightAt(point, false)
			return height, relief.WaterElevation(), err
		},
		ViewConfiguration: func(stars *uint8) (uint8, error) {
			if err := check(); err != nil {
				return 0, err
			}
			round, err := h.currentGlobeViewConfiguration(p, stars)
			if err != nil {
				return round, err
			}
			return round, check()
		},
		MaximumTravel: func() (float32, error) {
			if err := check(); err != nil {
				return 0, err
			}
			value, err := readMainCameraScalar(p, mainCameraMaximumTravel)
			if err != nil {
				return value, err
			}
			return value, check()
		},
		Suffix: suffix,
	})
}
