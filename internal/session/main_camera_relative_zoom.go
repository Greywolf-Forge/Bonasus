//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
	"errors"
)

func (h *services) changeMainCameraZoom(p gamecore.Provider, amount float32, out bool) (bool, error) {
	control := h.mainCamera
	calls, err := h.mainCameraZoomCalls(p, control)
	if err != nil {
		return false, err
	}
	return control.ChangeMainCameraZoom(amount, out, presentation.MainCameraRelativeZoomCalls{
		Zoom: calls,
		ShiftDown: func() (bool, error) {
			owner, err := postMenuOwner(p)
			if err != nil {
				return false, err
			}
			if owner != h || h.mainCamera != control || h.input == nil {
				return false, errors.New("relative camera input lost its actual Main/input owner")
			}
			return h.input.modifier(modifierShift) != 0, control.MainCameraControlReady()
		},
	})
}
