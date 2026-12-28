//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "city_lifecycle_sdk.h"
*/
import "C"

import (
	"errors"

	"bonasusx5/internal/gamecore"
)

func (h *services) citySetupSDKPrelude(p gamecore.Provider, city uintptr) error {
	y, err := h.cityCoordinateNow(p, city, 0)
	if err != nil {
		return err
	}
	x, err := h.cityCoordinateNow(p, city, 1)
	if err != nil {
		return err
	}
	var plot C.uintptr_t
	var failure C.x5_failure
	if C.x5_city_map_plot_v1(p.Handle, p.Base, C.int32_t(x), C.int32_t(y), &plot, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	if err := Check(p); err != nil {
		return err
	}
	var team C.int32_t
	if C.x5_city_active_team_v1(p.Handle, p.Base, &team, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	if err := Check(p); err != nil {
		return err
	}
	var ignored C.int32_t
	if C.x5_city_plot_bonus_v1(p.Handle, p.Base, plot, team, &ignored, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	return Check(p)
}

func (h *services) cityFoundTimeNow(p gamecore.Provider) (int32, error) {
	owner, err := postMenuOwner(p)
	if err != nil {
		return 0, err
	}
	if owner != h {
		return 0, errors.New("City FOUND read has a foreign host")
	}
	var ticks C.int32_t
	var failure C.x5_failure
	if C.x5_city_found_time_v1(p.Handle, p.Base, &ticks, &failure) == 0 {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}
	return int32(ticks), Check(p)
}

func (h *services) citySetLayoutDirty(p gamecore.Provider, city uintptr, dirty bool) error {
	if err := h.checkCityPreparationSDK(p, city); err != nil {
		return err
	}
	var value C.uint8_t
	if dirty {
		value = 1
	}
	var failure C.x5_failure
	if C.x5_city_set_layout_dirty_v1(p.Handle, p.Base, C.uintptr_t(city), value, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	return Check(p)
}
