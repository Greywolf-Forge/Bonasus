//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "entity_audio_queries.h"
#include "city_preparation_sdk.h"
#include "city_layout.h"
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"errors"
	"unsafe"
)

func (h *services) cityPlotSizeNow(p gamecore.Provider) (float32, error) {
	owner, err := postMenuOwner(p)
	if err != nil {
		return 0, err
	}
	if owner != h {
		return 0, errors.New("City PLOT_SIZE read has a foreign Engine")
	}
	var value C.x5_entity_audio_value
	var failure C.x5_failure
	if C.x5_entity_audio_query_v1(p.Handle, p.Base, C.X5_EQ_PLOT_SIZE, &value, &failure) == 0 {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}
	return float32(value.real), Check(p)
}

func (h *services) checkCityPreparationSDK(p gamecore.Provider, city uintptr) error {
	owner, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	if owner != h || city == 0 {
		return errors.New("City preparation read outside its actual SDK owner")
	}
	return nil
}

func (h *services) cityVisibleBuildingsNow(p gamecore.Provider, city uintptr) ([]int32, int32, error) {
	if err := h.checkCityPreparationSDK(p, city); err != nil {
		return nil, 0, err
	}
	var packet C.x5_city_visible_buildings
	var failure C.x5_failure
	if C.x5_city_visible_buildings_v1(p.Handle, p.Base, C.uintptr_t(city), &packet, &failure) == 0 {
		return nil, 0, errors.New(C.GoString(&failure.text[0]))
	}
	defer C.x5_city_visible_buildings_drop(packet.owner)
	if err := Check(p); err != nil {
		return nil, 0, err
	}
	ids := make([]int32, int(packet.count))
	for i, value := range unsafe.Slice(packet.ids, len(ids)) {
		ids[i] = int32(value)
	}
	return ids, int32(packet.generics), nil
}

func (h *services) cityBuildingLabelNow(p gamecore.Provider, city uintptr, id int32) (string, error) {
	if err := h.checkCityPreparationSDK(p, city); err != nil {
		return "", err
	}
	if id < 0 {
		return "", errors.New("City building label reached negative SDK ordinal")
	}
	var label *C.char
	var failure C.x5_failure
	if C.x5_city_building_label_v1(p.Handle, p.Base, C.uintptr_t(city), C.int32_t(id), &label, &failure) == 0 {
		return "", errors.New(C.GoString(&failure.text[0]))
	}
	if err := Check(p); err != nil {
		return "", err
	}
	return h.codePage.Decode([]byte(C.GoString(label)))
}

func (h *services) cityVisibilityNow(p gamecore.Provider, city uintptr, id int32) (float32, error) {
	if err := h.checkCityPreparationSDK(p, city); err != nil {
		return 0, err
	}
	var value C.float
	var failure C.x5_failure
	if C.x5_city_visibility_priority_v1(p.Handle, p.Base, C.uintptr_t(city), C.int32_t(id), &value, &failure) == 0 {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}
	return float32(value), Check(p)
}

func (h *services) cityCoordinateNow(p gamecore.Provider, city uintptr, axis uint8) (int32, error) {
	if err := h.checkCityPreparationSDK(p, city); err != nil {
		return 0, err
	}
	var value C.int32_t
	var failure C.x5_failure
	if C.x5_city_coordinate_v1(p.Handle, p.Base, C.uintptr_t(city), C.uint8_t(axis), &value, &failure) == 0 {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}
	return int32(value), Check(p)
}
