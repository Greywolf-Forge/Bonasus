//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "unit_sub_queries.h"
#include "entity_audio_queries.h"
*/
import "C"

import "errors"

func (r visualGenericReceiver) value(op, id int32, plot uintptr) (C.x5_unit_query_value, error) {
	var value C.x5_unit_query_value
	if err := r.check(); err != nil {
		return value, err
	}
	var failure C.x5_failure
	if C.x5_visual_mission_value_v1(r.provider.Handle, r.provider.Base, C.int32_t(op), C.int32_t(id), C.uintptr_t(plot), &value, &failure) == 0 {
		return value, errors.New(C.GoString(&failure.text[0]))
	}
	return value, r.check()
}
func (r visualGenericReceiver) missionEvent(mission int32) (int32, error) {
	v, err := r.value(C.X5_UQ_MISSION_EVENT, mission, 0)
	return int32(v.integer), err
}
func (r visualGenericReceiver) eventPath(event int32) (int32, error) {
	v, err := r.value(C.X5_UQ_EVENT_PATH, event, 0)
	return int32(v.integer), err
}
func (r visualGenericReceiver) eventEffect(event int32) (int32, error) {
	v, err := r.value(C.X5_UQ_EVENT_EFFECT, event, 0)
	return int32(v.integer), err
}
func (r visualGenericReceiver) pathCategory(path int32) (int32, error) {
	v, err := r.value(C.X5_UQ_PATH_FIRST_CATEGORY, path, 0)
	return int32(v.integer), err
}
func (r visualGenericReceiver) plotPoint(plot uintptr) ([3]float32, error) {
	v, err := r.value(C.X5_UQ_PLOT_POINT, 0, plot)
	return [3]float32{float32(v.point[0]), float32(v.point[1]), float32(v.point[2])}, err
}

func (r visualGenericReceiver) mapValue(op int32) (C.x5_entity_audio_value, error) {
	var value C.x5_entity_audio_value
	if err := r.check(); err != nil {
		return value, err
	}
	var failure C.x5_failure
	if C.x5_entity_audio_query_v1(r.provider.Handle, r.provider.Base, C.int32_t(op), &value, &failure) == 0 {
		return value, errors.New(C.GoString(&failure.text[0]))
	}
	return value, r.check()
}
func (r visualGenericReceiver) mapWrapX() (bool, error) {
	v, e := r.mapValue(C.X5_EQ_WRAP_X)
	return v.integer != 0, e
}
func (r visualGenericReceiver) mapWrapY() (bool, error) {
	v, e := r.mapValue(C.X5_EQ_WRAP_Y)
	return v.integer != 0, e
}
func (r visualGenericReceiver) mapWidth() (int32, error) {
	v, e := r.mapValue(C.X5_EQ_WIDTH)
	return int32(v.integer), e
}
func (r visualGenericReceiver) mapHeight() (int32, error) {
	v, e := r.mapValue(C.X5_EQ_HEIGHT)
	return int32(v.integer), e
}
func (r visualGenericReceiver) plotSize() (float32, error) {
	v, e := r.mapValue(C.X5_EQ_PLOT_SIZE)
	return float32(v.real), e
}

func (r visualGenericReceiver) categoryBase(category int32) (int32, error) {
	v, err := r.value(C.X5_UQ_CATEGORY_BASE, category, 0)
	return int32(v.integer), err
}
