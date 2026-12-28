//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
	"errors"
)

type WorldCameraBootstrap interface {
	PrepareWorldCamera(incarnation uint32, surface *terrain.Surface, lens presentation.OrdinaryLens, topology presentation.CameraMap, camera presentation.WorldFrame) (presentation.WorldFrame, error)
	CompleteWorldCamera(incarnation uint32, camera presentation.WorldFrame) error
}

func BindWorldCameraBootstrap(p gamecore.Provider, receiver WorldCameraBootstrap) (func(), error) {
	h, err := preMenuOwner(p)
	if err != nil {
		return nil, err
	}
	if receiver == nil || !h.render.live || h.render.cameraBootstrap != nil {
		return nil, errors.New("initial camera requires one live renderer receiver")
	}
	epoch := h.render.epoch
	h.render.cameraBootstrap = receiver
	return func() {
		if h.render.epoch == epoch {
			h.render.cameraBootstrap = nil
		}
	}, nil
}

func (h *services) prepareInitialUnitCamera(p gamecore.Provider) error {
	state := &h.unitFrame
	if !h.render.live || !h.plots.live || h.landscape == nil || h.render.cameraBootstrap == nil {
		return errors.New("Unit setup requires the constructed Landscape and initial camera receiver")
	}
	if state.incarnation == h.render.epoch {
		if !state.faderObserved {
			return errors.New("initial Unit camera continuation was not completed")
		}
		return nil
	}
	if h.mainCamera == nil {
		return errors.New("initial Unit camera lost the pre-Land Main owner")
	}
	if err := h.mainCamera.MainCameraControlReady(); err != nil {
		return err
	}
	surface, err := captureTerrain(p, false, true)
	if err != nil {
		return err
	}
	lens, topology, err := OrdinaryCamera(p, surface)
	if err != nil {
		return err
	}
	physicalMain, physicalDetail := h.mainCamera, h.unitFrame.detailManager
	cold, err := h.observePhysicalMainCamera(p)
	if err != nil {
		return err
	}
	frame, err := h.render.cameraBootstrap.PrepareWorldCamera(h.render.epoch, surface, lens, topology, cold)
	if err != nil {
		return err
	}
	if frame != cold {
		return errors.New("initial renderer changed the detached physical Main observation")
	}
	if err := h.observeUnitCamera(p, frame); err != nil {
		return err
	}
	if h.mainCamera != physicalMain || h.unitFrame.detailManager != physicalDetail {
		return errors.New("initial Detail callback replaced the observed physical Main/manager")
	}
	if err := h.observeMainCameraScript(p, &frame, physicalMain); err != nil {
		return err
	}

	if err := h.render.cameraBootstrap.CompleteWorldCamera(h.render.epoch, frame); err != nil {
		return err
	}

	state.incarnation, state.ordinal = h.render.epoch, 0
	return nil
}
