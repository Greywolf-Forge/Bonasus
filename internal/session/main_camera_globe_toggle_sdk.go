//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
)

func (h *services) toggleMainCameraGlobe(p gamecore.Provider) error {
	return h.engineState.toggleGlobeSource(mainGlobeToggleCalls{
		focused: func() (bool, error) { return InterfaceFocused(p) },
		detail: func() (*detailManager, error) {
			if err := h.checkDetailOwner(p); err != nil {
				return nil, err
			}
			return h.unitFrame.detailManager, nil
		},
		minimum: func() (float32, error) {
			return readMainCameraScalar(p, mainCameraMinimumDistance)
		},
		load: h.loadDetailSource,
		mode: func() (uint32, error) {
			owner, err := postMenuOwner(p)
			if err != nil {
				return 0, err
			}
			return owner.currentDetailMode()
		},
		currentZoom: func() (float32, error) {
			if err := Check(p); err != nil {
				return 0, err
			}
			control := h.mainCamera
			if control == nil {
				return 0, errors.New("globe toggle has no main camera")
			}
			return control.MainCameraCurrentZoom()
		},
		setZoom: func(value float32) error {
			owner, err := postMenuOwner(p)
			if err != nil {
				return err
			}
			return owner.setMainCameraZoom(p, value)
		},
	})
}
