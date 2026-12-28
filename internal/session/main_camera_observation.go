//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

func MainCameraDestination(p gamecore.Provider) (int32, [3]float32, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return 0, [3]float32{}, err
	}
	return h.mainCamera.MainCameraDestination()
}

func (h *services) observePhysicalMainCamera(p gamecore.Provider) (presentation.WorldFrame, error) {
	control := h.mainCamera
	check := func() error {
		owner, err := postMenuOwner(p)
		if err != nil {
			return err
		}
		if owner != h || control == nil || h.mainCamera != control {
			return errors.New("physical camera observation lost its Main/SDK owner")
		}
		return control.MainCameraControlReady()
	}
	if err := check(); err != nil {
		return presentation.WorldFrame{}, err
	}
	width, height, err := h.readMainCameraPixels(p)
	if err != nil {
		return presentation.WorldFrame{}, err
	}
	if err := check(); err != nil {
		return presentation.WorldFrame{}, err
	}
	frame, err := control.ObserveMainCamera(width, height, h.unitFrame.detailManager.cameraMaximum)
	if err != nil {
		return presentation.WorldFrame{}, err
	}
	frame.FlightMouse = control.CaptureFlightMouse() && h.cameraNavigationAllowed()

	if h.unitFrame.cameraRequestIncarnation == h.render.epoch {
		frame.CameraRequestSerial = h.unitFrame.cameraRequestFrontier
	}
	relief, ok := h.landscape.(*terrain.Relief)
	if !ok {
		return presentation.WorldFrame{}, errors.New("main camera observation requires the active landscape")
	}
	return relief.TargetCamera(frame)
}

func (h *services) observeMainCameraScript(p gamecore.Provider, frame *presentation.WorldFrame, control *presentation.OrdinaryZoom) error {
	if frame == nil || !frame.PhysicalMain {
		return errors.New("script observation requires the same physical Main frame")
	}
	manager := h.unitFrame.detailManager
	check := func() error {
		if err := h.checkDetailOwner(p); err != nil {
			return err
		}
		if control == nil || h.mainCamera != control || h.unitFrame.detailManager != manager {
			return errors.New("script observation lost its Main/Detail owner")
		}
		return control.MainCameraControlReady()
	}
	if err := check(); err != nil {
		return err
	}

	var minimum float32
	capacity, err := manager.globeCameraDistanceAt(1, func() (float32, error) {
		if err := check(); err != nil {
			return 0, err
		}
		value, err := readMainCameraScalar(p, mainCameraMinimumDistance)
		if err != nil {
			return value, err
		}
		minimum = value
		return value, check()
	})
	if err != nil {
		return err
	}
	fader, err := h.detailFader(p, "DF_SKY")
	if err != nil {
		return err
	}
	keys, err := fader.keysNow()
	if err != nil {
		return err
	}
	canToggle := !(capacity < keys[0].At)
	if err := check(); err != nil {
		return err
	}
	mode, err := manager.currentMode()
	if err != nil {
		return err
	}
	phase := presentation.GlobeNear
	if mode == 4 {
		phase = presentation.GlobeTransition
	} else if mode == 8 {
		phase = presentation.GlobeFar
	}
	snapshot, err := control.ObserveMainCameraScript(phase, canToggle)
	if err != nil {
		return err
	}

	if desired, out := control.PendingZoomOut(); out && canToggle && phase == presentation.GlobeNear {
		distance, err := manager.globeCameraDistanceAt(desired, func() (float32, error) { return minimum, nil })
		if err != nil {
			return err
		}
		snapshot.PrepareGlobe = distance >= keys[0].At
	}
	frame.Script = snapshot
	return nil
}
