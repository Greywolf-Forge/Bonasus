//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
)

func (h *services) setMainCameraZoom(p gamecore.Provider, value float32) error {
	control := h.mainCamera
	calls, err := h.mainCameraZoomCalls(p, control)
	if err != nil {
		return err
	}
	_, err = control.SetMainCameraZoom(value, calls)
	return err
}

func (h *services) mainCameraZoomCalls(p gamecore.Provider, control *presentation.OrdinaryZoom) (presentation.MainCameraZoomCalls, error) {
	check := func() error {
		owner, err := postMenuOwner(p)
		if err != nil {
			return err
		}
		if owner != h || control == nil || h.mainCamera != control {
			return errors.New("camera zoom lost its SDK session")
		}
		return control.MainCameraControlReady()
	}
	if err := check(); err != nil {
		return presentation.MainCameraZoomCalls{}, err
	}
	startup, err := h.mainCameraInterpolationCalls(p, control)
	if err != nil {
		return presentation.MainCameraZoomCalls{}, err
	}
	return presentation.MainCameraZoomCalls{
		Startup: startup,
		GlobeLast: func() (float32, error) {
			if err := check(); err != nil {
				return 0, err
			}
			fader, err := h.detailFader(p, "DF_GLOBE_TERRAIN")
			if err != nil {
				return 0, err
			}
			keys, err := fader.keysNow()
			if err != nil {
				return 0, err
			}
			value := keys[len(keys)-1].At
			return value, check()
		},
	}, nil
}
