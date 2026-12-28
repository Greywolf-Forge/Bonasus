//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "city_meter_sdk.h"
*/
import "C"

import (
	"errors"
	"math"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

var cityBillboardMeterWidth = float32(pc24.Sub(float64(math.Float32frombits(0x42ffdeb8)), 8))
var cityBillboardMeterHeight = float32(14)

func (h *services) cityMeterTypeCount(p gamecore.Provider) (uint32, error) {
	owner, err := postMenuOwner(p)
	if err != nil {
		return 0, err
	}
	if owner != h {
		return 0, errors.New("City meter count outside its SDK owner")
	}
	var count C.int32_t
	var failure C.x5_failure
	if C.x5_city_meter_count_v1(p.Handle, p.Base, &count, &failure) == 0 {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}
	return uint32(count), Check(p)
}

type cityMeterColors struct{ token unsafe.Pointer }

func newCityMeterColors() (*cityMeterColors, error) {
	rows := &cityMeterColors{token: C.x5_city_meter_colors_new_v1()}
	if rows.token == nil {
		return rows, errors.New("City meter temporary vector allocation failed")
	}
	return rows, nil
}

func (h *services) fillCityMeterColors(p gamecore.Provider, city uintptr, rows *cityMeterColors, food bool) error {
	owner, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	if owner != h || city == 0 || rows == nil || rows.token == nil {
		return errors.New("City meter colors lost their actual SDK/vector owner")
	}
	kind := C.int32_t(C.X5_CITY_METER_PRODUCTION)
	if food {
		kind = C.X5_CITY_METER_FOOD
	}
	var failure C.x5_failure
	if C.x5_city_meter_colors_fill_v1(p.Handle, p.Base, C.uintptr_t(city), kind, rows.token, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	return Check(p)
}

func (rows *cityMeterColors) store(bank *presentation.CurrentMeterBank) error {
	if rows == nil || rows.token == nil || bank == nil {
		return errors.New("City meter color loop lacks its retained owners")
	}
	for index := uint64(0); ; index++ {
		var present C.int32_t
		var value C.x5_bar_color
		if C.x5_city_meter_color_at_v1(rows.token, C.size_t(index), &present, &value) == 0 {
			return errors.New("City meter color loop lost its actual vector")
		}
		if present == 0 {
			return nil
		}
		if index > math.MaxUint32 {
			return errors.New("City meter color index exceeds native caller word")
		}
		if err := bank.SetTypeColor(uint32(index), [4]float32{float32(value.r), float32(value.g), float32(value.b), float32(value.a)}); err != nil {
			return err
		}
	}
}

func (rows *cityMeterColors) close() {
	if rows != nil && rows.token != nil {
		C.x5_city_meter_colors_drop_v1(rows.token)
		rows.token = nil
	}
}
