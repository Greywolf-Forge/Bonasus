//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "city_billboard_star_city.h"
*/
import "C"

import (
	"errors"

	"bonasusx5/internal/gamecore"
)

func (h *services) cityBillboardStarCity(p gamecore.Provider, city uintptr) (bool, error) {
	owner, err := postMenuOwner(p)
	if err != nil {
		return false, err
	}
	if owner != h || city == 0 {
		return false, errors.New("City Billboard isStarCity left its SDK owner")
	}
	var value C.int32_t
	var failure C.x5_failure
	if C.x5_city_billboard_star_city_v1(p.Handle, p.Base, C.uintptr_t(city), &value, &failure) == 0 {
		return false, errors.New(C.GoString(&failure.text[0]))
	}
	return value != 0, Check(p)
}
