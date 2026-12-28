//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "city_ground_sdk.h"
*/
import "C"

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/lsystem"
)

func (h *services) cityPlotPoint(p gamecore.Provider, city uintptr) ([2]float32, error) {
	owner, err := postMenuOwner(p)
	if err != nil {
		return [2]float32{}, err
	}
	if owner != h || city == 0 {
		return [2]float32{}, errors.New("City plot point outside its SDK owner")
	}
	var x, y C.float
	var failure C.x5_failure
	if C.x5_city_plot_point_v1(p.Handle, p.Base, C.uintptr_t(city), &x, &y, &failure) == 0 {
		return [2]float32{}, errors.New(C.GoString(&failure.text[0]))
	}
	return [2]float32{float32(x), float32(y)}, Check(p)
}

func (h *services) cityAttributeSource(p gamecore.Provider, city uintptr) lsystem.CityAttributeSource {
	validate := func() error {
		owner, err := postMenuOwner(p)
		if err != nil {
			return err
		}
		if owner != h || city == 0 {
			return errors.New("City attribute outside its SDK owner")
		}
		return nil
	}
	ordinal := func(kind C.int32_t) (int, error) {
		if err := validate(); err != nil {
			return 0, err
		}
		var value C.int32_t
		var failure C.x5_failure
		if C.x5_city_attribute_ordinal_v1(p.Handle, p.Base, C.uintptr_t(city), kind, &value, &failure) == 0 {
			return 0, errors.New(C.GoString(&failure.text[0]))
		}
		return int(value), Check(p)
	}
	return lsystem.CityAttributeSource{
		Era:   func() (int, error) { return ordinal(C.X5_CITY_ATTRIBUTE_ERA) },
		Style: func() (int, error) { return ordinal(C.X5_CITY_ATTRIBUTE_STYLE) },
		NameKey: func() (string, error) {
			if err := validate(); err != nil {
				return "", err
			}
			var value *C.x5_wide
			var length C.size_t
			var failure C.x5_failure
			if C.x5_city_name_key_v1(p.Handle, p.Base, C.uintptr_t(city), &value, &length, &failure) == 0 {
				return "", errors.New(C.GoString(&failure.text[0]))
			}
			if err := Check(p); err != nil {
				return "", err
			}
			return wideText(value, length)
		},
	}
}

func (h *services) cityPlotPointX(p gamecore.Provider, city uintptr) (float32, error) {
	return h.cityPlotAxis(p, city, C.X5_CITY_PLOT_X)
}
func (h *services) cityPlotPointY(p gamecore.Provider, city uintptr) (float32, error) {
	return h.cityPlotAxis(p, city, C.X5_CITY_PLOT_Y)
}
func (h *services) cityPlotAxis(p gamecore.Provider, city uintptr, axis C.int32_t) (float32, error) {
	owner, err := postMenuOwner(p)
	if err != nil {
		return 0, err
	}
	if owner != h || city == 0 {
		return 0, errors.New("City plot axis outside its SDK owner")
	}
	var value C.float
	var failure C.x5_failure
	if C.x5_city_plot_axis_v1(p.Handle, p.Base, C.uintptr_t(city), axis, &value, &failure) == 0 {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}
	return float32(value), Check(p)
}
