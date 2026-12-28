//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
)

func (h *services) resetMainCameraAfterLoading(p gamecore.Provider) error {
	control := h.mainCamera
	if control == nil {
		if h.mainCameraPending != nil || h.mainCameraFailure != nil {
			return &nap.UnsupportedCurrent{Operation: "camera loading was interrupted"}
		}
		return nil
	}
	calls, err := h.mainCameraInterpolationCalls(p, control)
	if err != nil {
		return err
	}
	return control.ResetMainCameraAfterLoading(calls)
}
