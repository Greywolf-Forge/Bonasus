//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (w *Window) applyWaterRoleCamera(target *waterTarget, frame presentation.WorldFrame) error {
	if _, err := w.currentWaterDrawContext(target); err != nil {
		return err
	}
	camera := frame.CurrentShaderDrawCamera()
	if !camera.PerspectiveKnown {
		return errors.New("Water role has no observed camera projection")
	}
	state, err := w.observeCurrentSourceCameraState(w.RendererIdentity, w.currentShaderCapabilities)
	if err != nil {
		return err
	}
	packet, err := makePrivateSceneCameraPacket(
		nap.CurrentCameraState{Orthographic: !camera.Perspective, Frustum: camera.Frustum, Viewport: [4]float32{0, 1, 1, 0}},
		lsystem.DefinitionTransform{Rotation: camera.Basis, Translation: camera.Eye},
		int32(target.initial.width), int32(target.initial.height), state)
	if err != nil {
		return err
	}
	accepted, err := w.privateSceneNativeCameraSet(target.initial.camera, true,
		packet.rawView, packet.rawProjection, packet.orthographic, packet.pixelViewport)
	if err != nil {
		return err
	}
	if !accepted {
		return errors.New("provider refused the actual Water group camera")
	}
	_, err = w.currentWaterDrawContext(target)
	return err
}
