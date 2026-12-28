//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "city_lifecycle_sdk.h"
#include "city_info.h"
*/
import "C"

import (
	"errors"

	"bonasusx5/internal/gamecore"
)

func (h *services) citySpatialRevealed(p gamecore.Provider, c *cityEntityRuntime) (bool, error) {
	owner, err := postMenuOwner(p)
	if err != nil {
		return false, err
	}
	if owner != h || c == nil || c.binding == nil || c.binding.cityCurrent != c {
		return false, errors.New("City revelation lost its actual SDK owner")
	}
	var team C.int32_t
	var failure C.x5_failure
	if C.x5_city_active_team_v1(p.Handle, p.Base, &team, &failure) == 0 {
		return false, errors.New(C.GoString(&failure.text[0]))
	}
	if err := Check(p); err != nil {
		return false, err
	}
	city := c.binding.sdk
	if err := h.checkCityPreparationSDK(p, city); err != nil {
		return false, err
	}
	address := C.uintptr_t(city)
	var revealed C.uchar
	if C.x5_city_reveals(p.Handle, p.Base, C.int(team), &address, &revealed, C.size_t(1), &failure) == 0 {
		return false, errors.New(C.GoString(&failure.text[0]))
	}
	return revealed != 0, Check(p)
}
