//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "bonasusx5/internal/nap"

type currentSourceCameraState struct {
	observed   bool
	deviceLost bool
	reverseX   bool
}

func (w *Window) initializeCurrentSourceCameraForNewRenderer() {
	w.sourceCameraState = currentSourceCameraState{
		observed: true, deviceLost: false, reverseX: false,
	}
}

func (w *Window) invalidateCurrentSourceCameraState() {
	w.sourceCameraState = currentSourceCameraState{}
}

func (w *Window) InvalidateCurrentSourceCameraState() error {
	if err := w.check(); err != nil {
		return err
	}
	w.invalidateCurrentSourceCameraState()
	return nil
}

func (state currentSourceCameraState) admitPerspective() error {
	if !state.observed {
		return &nap.UnsupportedCurrent{Operation: "VIEWPROJ requires observed source renderer camera state"}
	}
	if state.deviceLost {
		return &nap.UnsupportedCurrent{Operation: "VIEWPROJ source renderer camera writes are suspended by device loss"}
	}
	if state.reverseX {
		return &nap.UnsupportedCurrent{Operation: "VIEWPROJ reversed source projection is not qualified"}
	}
	return nil
}

func (p *GeometryResidency) currentShaderCameraState() (currentSourceCameraState, error) {
	if err := p.check(); err != nil {
		return currentSourceCameraState{}, err
	}
	return p.w.observeCurrentSourceCameraState(p.w.RendererIdentity, p.w.currentShaderCapabilities)
}

func (w *Window) observeCurrentSourceCameraState(identity func() (RendererIdentity, error), capability func() (bool, uint32, error)) (currentSourceCameraState, error) {
	state := w.sourceCameraState
	if err := state.admitPerspective(); err != nil {
		return currentSourceCameraState{}, err
	}
	if _, err := observeCurrentSourceDeviceContext(identity, capability); err != nil {
		w.invalidateCurrentSourceCameraState()
		return currentSourceCameraState{}, err
	}
	return state, nil
}
