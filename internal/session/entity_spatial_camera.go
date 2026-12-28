//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "entity_spatial_camera.h"
*/
import "C"

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

func (h *services) currentEntitySpatialImages(p gamecore.Provider, frame presentation.WorldFrame) ([]terrain.CameraImage, error) {
	if h == nil {
		return nil, errors.New("spatial camera lacks its Engine owner")
	}
	if h.landscape == nil {
		return nil, nil
	}
	if _, err := h.currentEntitySpatial(); err != nil {
		return nil, err
	}
	relief, ok := h.landscape.(*terrain.Relief)
	if !ok || relief == nil {
		return nil, errors.New("spatial camera requires the current actual landscape")
	}
	target := [2]float32{float32(frame.Target[0]), float32(frame.Target[1])}
	return relief.CameraImagesWithQueries(frame, target, func(axis int) (bool, error) {
		return h.currentMapWrap(p, axis)
	})
}

func (h *services) currentMapWrap(p gamecore.Provider, axis int) (bool, error) {
	owner, err := postMenuOwner(p)
	if err != nil {
		return false, err
	}
	if owner != h {
		return false, errors.New("spatial camera reached another Engine owner")
	}
	var value C.int32_t
	var failure C.x5_failure
	if C.x5_entity_spatial_wrap_v1(p.Handle, p.Base, C.int32_t(axis), &value, &failure) == 0 {
		return false, errors.New(C.GoString(&failure.text[0]))
	}
	return value != 0, Check(p)
}
