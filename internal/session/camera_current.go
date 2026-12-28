//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/presentation"
)

func (h *services) currentCameraPreviousLook() (int32, error) {
	if h != nil && h.unitFrame.initialized {
		if request := h.pointer.entityQueryPending; request != nil {
			if request.finished || request.host != h || request.world != h.render.spatial || request.sample.View.Perspective == nil {
				return 0, errors.New("camera previous-look lost its actual pending Entity query")
			}
			return request.sample.View.Perspective.Current.Look.Value()
		}
	}
	if h == nil || !h.unitFrame.initialized || h.unitFrame.activeFrame == nil {
		return 0, errors.New("camera previous-look requires the active physical Engine frame")
	}
	return h.unitFrame.activeFrame.Camera.Current.Look.Value()
}

func (h *services) observeCameraRequests(frame presentation.WorldFrame) error {
	serial := frame.CameraRequestSerial
	state := &h.unitFrame
	prior := uint64(0)
	if state.cameraRequestIncarnation == h.render.epoch {
		prior = state.cameraRequestFrontier
	}
	if serial < prior {
		return errors.New("camera source request frontier regressed in the same WORLD")
	}
	if serial != 0 {
		if !frame.Current.Look.Known || h.camera == nil ||
			h.camera.Incarnation != h.render.epoch || serial > h.camera.SourceSerial {
			return errors.New("camera source request frontier lacks its actual owner/publication")
		}
	}
	state.cameraRequestIncarnation, state.cameraRequestFrontier = h.render.epoch, serial
	return nil
}
