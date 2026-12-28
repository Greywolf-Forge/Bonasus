//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "globe_view_sdk.h"
*/
import "C"

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
)

func (h *services) globeViewActiveTeam(p gamecore.Provider) (int32, error) {
	if err := h.checkDetailOwner(p); err != nil {
		return 0, err
	}
	var out C.int32_t
	var failure C.x5_failure
	if C.x5_globe_view_active_team_v1(p.Handle, p.Base, &out, &failure) == 0 {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}
	return int32(out), Check(p)
}

func (h *services) globeViewConfiguration(p gamecore.Provider, team int32, stars *uint8) (uint8, error) {
	if err := h.checkDetailOwner(p); err != nil {
		return 0, err
	}
	if stars == nil {
		return 0, errors.New("Globe configuration lacks its actual stars out-cell")
	}
	inout := C.uint8_t(*stars)
	var round C.uint8_t
	var failure C.x5_failure
	ok := C.x5_globe_view_configuration_v1(p.Handle, p.Base, C.int32_t(team), &inout, &round, &failure)
	*stars = uint8(inout)
	if ok == 0 {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}
	if err := Check(p); err != nil {
		return 0, err
	}
	return uint8(round), nil
}

func (h *services) globeViewIsWrap(p gamecore.Provider) (uint8, error) {
	if err := h.checkDetailOwner(p); err != nil {
		return 0, err
	}
	var out C.uint8_t
	var failure C.x5_failure
	if C.x5_globe_view_is_wrap_v1(p.Handle, p.Base, &out, &failure) == 0 {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}
	return uint8(out), Check(p)
}

func (h *services) currentGlobeViewConfiguration(p gamecore.Provider, stars *uint8) (uint8, error) {
	if err := h.checkDetailOwner(p); err != nil {
		return 0, err
	}
	globe, err := h.currentGlobeRenderer()
	if err != nil {
		return 0, err
	}
	if globe == nil {
		return 0, &nap.UnsupportedCurrent{Operation: "globe view has no map"}
	}
	return globe.ViewConfiguration(stars, nap.CurrentGlobeViewInputs{
		ActiveTeam: func() (int32, error) { return h.globeViewActiveTeam(p) },
		Configuration: func(team int32, stars *uint8) (uint8, error) {
			return h.globeViewConfiguration(p, team, stars)
		},
		IsWrap: func() (uint8, error) { return h.globeViewIsWrap(p) },
		WrapX:  func() (bool, error) { return h.currentMapWrap(p, 0) },
		WrapY:  func() (bool, error) { return h.currentMapWrap(p, 1) },
	})
}
