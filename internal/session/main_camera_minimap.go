//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/minimap"
	"bonasusx5/internal/terrain"
)

func MinimapCamera(p gamecore.Provider) (gfc.MinimapCameraMain, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return gfc.MinimapCameraMain{}, err
	}
	z := h.mainCamera
	if z == nil {
		return gfc.MinimapCameraMain{Absent: true}, h.mainCameraFailure
	}
	changed, err := z.MainCameraChangedForMinimap()
	if err != nil {
		return gfc.MinimapCameraMain{}, err
	}
	return gfc.MinimapCameraMain{Changed125: changed, Corners: func() ([4][3]float32, error) {
		return z.MainCameraMinimapCorners(func() (float32, error) {
			relief, ok := h.landscape.(*terrain.Relief)
			if !ok || relief == nil || h.mainCamera != z {
				return 0, errors.New("minimap ray lost its Main camera or landscape")
			}
			return relief.WaterElevation(), nil
		})
	}}, nil
}

func MinimapLandscape(p gamecore.Provider) (view minimap.Projection, err error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return view, err
	}
	relief, ok := h.landscape.(*terrain.Relief)
	if !ok || relief == nil {
		return view, errors.New("minimap camera requires the live landscape contour")
	}
	view.Contour, err = relief.CameraFitContour()
	if err != nil {
		return view, err
	}
	for axis := range view.Wrap {
		view.Wrap[axis], err = h.currentMapWrap(p, axis)
		if err != nil {
			return view, err
		}
	}
	if h.mainCamera == nil {
		return view, errors.New("minimap landscape lost the captured Main camera")
	}
	startup := h.mainCameraStartupCalls(p)
	view.YawDegrees, err = h.mainCamera.MainCameraMinimapYaw(startup.MaximumYaw, startup.MinimumYaw)
	return view, err
}
