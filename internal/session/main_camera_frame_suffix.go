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

func (h *services) applyMainCameraFrameSuffix(p gamecore.Provider, control *presentation.OrdinaryZoom, originalDelta float32) error {
	calls, err := h.mainCameraFrameSuffixCalls(p, control)
	if err != nil {
		return err
	}
	return control.ApplyMainCameraFrameSuffix(originalDelta, calls)
}

func (h *services) mainCameraFrameSuffixCalls(p gamecore.Provider, control *presentation.OrdinaryZoom) (presentation.MainCameraFrameSuffixCalls, error) {
	checkOwner := func() error {
		owner, err := postMenuOwner(p)
		if err != nil {
			return err
		}
		if owner != h || control == nil || h.mainCamera != control {
			return errors.New("camera frame completion lost its SDK session")
		}
		return nil
	}
	if err := checkOwner(); err != nil {
		return presentation.MainCameraFrameSuffixCalls{}, err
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
	startup := h.mainCameraStartupCalls(p)
	return presentation.MainCameraFrameSuffixCalls{
		WrapEye: func(eye [3]float32) ([3]float32, error) {
			if err := checkOwner(); err != nil {
				return eye, err
			}
			relief, ok := h.landscape.(*terrain.Relief)
			if !ok {
				return eye, &nap.UnsupportedCurrent{Operation: "camera frame completion has no terrain"}
			}
			return relief.CameraWrapEyeWithQueries(eye, func(axis int) (bool, error) {
				if err := checkOwner(); err != nil {
					return false, err
				}
				value, err := h.currentMapWrap(p, axis)
				if err != nil {
					return value, err
				}
				return value, checkOwner()
			})
		},
		Maximum:    startup.Maximum,
		GlobeFirst: fresh(startup.GlobeFirst),
		Minimum:    fresh(startup.Minimum),
		FarClipHeight: fresh(func() (float32, error) {
			return readMainCameraScalar(p, mainCameraFarClipHeight)
		}),
		NearFarRatio: fresh(func() (float32, error) {
			return detailFloat(p, "CAMERA_NEAR_FAR_PLANE_RATIO")
		}),
		RandomFloat: fresh(func() (float32, error) {

			var value [1]float32
			err := drawFigureFloats(p, value[:])
			return value[0], err
		}),
	}, nil
}
