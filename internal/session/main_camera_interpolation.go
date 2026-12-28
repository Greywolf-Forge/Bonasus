//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
)

func (h *services) interpolateMainCameraCurrent(p gamecore.Provider, control *presentation.OrdinaryZoom, weight float32) error {
	calls, err := h.mainCameraInterpolationCalls(p, control)
	if err != nil {
		return err
	}
	return control.InterpolateMainCameraCurrent(weight, calls)
}

func (h *services) selectMainCameraCurrent(p gamecore.Provider, control *presentation.OrdinaryZoom, delta float32) error {
	calls, err := h.mainCameraInterpolationCalls(p, control)
	if err != nil {
		return err
	}
	return control.SelectMainCameraCurrent(delta, calls)
}

func (h *services) mainCameraInterpolationCalls(p gamecore.Provider, control *presentation.OrdinaryZoom) (presentation.MainCameraStartupCalls, error) {
	checkOwner := func() error {
		owner, err := postMenuOwner(p)
		if err != nil {
			return err
		}
		if owner != h || control == nil || h.mainCamera != control {
			return errors.New("camera interpolation lost its SDK session")
		}
		return control.MainCameraControlReady()
	}
	if err := checkOwner(); err != nil {
		return presentation.MainCameraStartupCalls{}, err
	}
	fresh := func(read func() (float32, error)) func() (float32, error) {
		return func() (float32, error) {
			if err := checkOwner(); err != nil {
				return 0, err
			}
			value, err := read()
			if err != nil {
				return value, err
			}
			return value, checkOwner()
		}
	}
	c := h.mainCameraStartupCalls(p)
	c.StartDistance = fresh(c.StartDistance)
	c.Minimum, c.GlobeFirst = fresh(c.Minimum), fresh(c.GlobeFirst)
	c.MaximumTurn, c.SpecialPitch = fresh(c.MaximumTurn), fresh(c.SpecialPitch)
	c.UpperPitch, c.LowerPitch = fresh(c.UpperPitch), fresh(c.LowerPitch)
	c.MaximumYaw, c.MinimumYaw = fresh(c.MaximumYaw), fresh(c.MinimumYaw)
	c.FieldOfView = fresh(c.FieldOfView)
	readOverride, readPixels, readCorrection := c.FieldOfViewOverride, c.Pixels, c.Correction
	c.FieldOfViewOverride = func() (int32, error) {
		if err := checkOwner(); err != nil {
			return 0, err
		}
		value, err := readOverride()
		if err != nil {
			return value, err
		}
		return value, checkOwner()
	}
	c.Pixels = func() (int32, int32, error) {
		if err := checkOwner(); err != nil {
			return 0, 0, err
		}
		width, height, err := readPixels()
		if err != nil {
			return width, height, err
		}
		return width, height, checkOwner()
	}
	c.Correction = func() ([9]float32, error) {
		if err := checkOwner(); err != nil {
			return [9]float32{}, err
		}
		value, err := readCorrection()
		if err != nil {
			return value, err
		}
		return value, checkOwner()
	}
	return c, nil
}
