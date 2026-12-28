// SPDX-License-Identifier: MIT
package gfc

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

func setSceneCameraFieldOfView(camera nap.CurrentCameraReference, diagonalDegrees, aspect float32) error {
	state, err := camera.State()
	if err != nil {
		return err
	}
	left, right, top, bottom := pc24.SceneCameraFrustumExtents(diagonalDegrees, aspect)
	state.Frustum[0], state.Frustum[1] = left, right
	state.Frustum[2], state.Frustum[3] = top, bottom
	return camera.SetFrustum(state.Frustum, state.Orthographic)
}

func setSceneCameraClipDistances(camera nap.CurrentCameraReference, near, far float32) error {
	state, err := camera.State()
	if err != nil {
		return err
	}
	if near != 0 {
		state.Frustum[4] = near
	}
	if far != 0 {
		state.Frustum[5] = far
	}
	return camera.SetFrustum(state.Frustum, state.Orthographic)
}
