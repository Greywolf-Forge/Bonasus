//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
)

func BorrowCameraZoom(p gamecore.Provider) (func(float32) error, error) {
	if err := Check(p); err != nil {
		return nil, err
	}
	h := activeClient.Load().host
	control := h.mainCamera
	return func(value float32) error {
		if err := Check(p); err != nil {
			return err
		}
		if activeClient.Load().host != h {
			return errors.New("CyCamera.SetZoom lost its borrowed Host owner")
		}
		if control == nil {
			return nil
		}
		if h.mainCamera != control {
			return errors.New("CyCamera.SetZoom references a replaced Main")
		}

		return h.setMainCameraZoom(p, value)
	}, nil
}
