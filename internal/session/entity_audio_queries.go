//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "entity_audio_queries.h"
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"errors"
)

type entitySoundSDKQueries struct {
	provider      gamecore.Provider
	host          *services
	validateOwner func() error
}

func (q entitySoundSDKQueries) check() error {
	if q.validateOwner == nil {
		return errors.New("entity sound has no physical owner check")
	}
	return q.validateOwner()
}

func (q entitySoundSDKQueries) scalar(op int32) (C.x5_entity_audio_value, error) {
	var value C.x5_entity_audio_value
	if err := q.check(); err != nil {
		return value, err
	}
	var failure C.x5_failure
	if C.x5_entity_audio_query_v1(q.provider.Handle, q.provider.Base, C.int32_t(op), &value, &failure) == 0 {
		return value, errors.New(C.GoString(&failure.text[0]))
	}
	return value, q.check()
}
func (q entitySoundSDKQueries) integer(op int32) (int32, error) {
	value, err := q.scalar(op)
	return int32(value.integer), err
}
func (q entitySoundSDKQueries) mapWrapX() (bool, error) {
	value, err := q.integer(C.X5_EQ_WRAP_X)
	return value != 0, err
}
func (q entitySoundSDKQueries) mapWrapY() (bool, error) {
	value, err := q.integer(C.X5_EQ_WRAP_Y)
	return value != 0, err
}
func (q entitySoundSDKQueries) mapWidth() (int32, error)  { return q.integer(C.X5_EQ_WIDTH) }
func (q entitySoundSDKQueries) mapHeight() (int32, error) { return q.integer(C.X5_EQ_HEIGHT) }
func (q entitySoundSDKQueries) footstepCount() (int32, error) {
	return q.integer(C.X5_EQ_FOOTSTEP_COUNT)
}
func (q entitySoundSDKQueries) plotSize() (float32, error) {
	value, err := q.scalar(C.X5_EQ_PLOT_SIZE)
	return float32(value.real), err
}
func (q entitySoundSDKQueries) footstepName(index int32) (string, error) {
	if err := q.check(); err != nil {
		return "", err
	}
	var name *C.char
	var failure C.x5_failure
	if C.x5_entity_footstep_name_v1(q.provider.Handle, q.provider.Base, C.int32_t(index), &name, &failure) == 0 {
		return "", errors.New(C.GoString(&failure.text[0]))
	}
	if err := q.check(); err != nil {
		return "", err
	}
	return q.host.codePage.Decode([]byte(C.GoString(name)))
}
func (q entitySoundSDKQueries) footstepScript(point [3]float32, index int32) (footstepResult, error) {
	if err := q.check(); err != nil {
		return footstepResult{}, err
	}
	var result C.x5_footstep_result
	var failure C.x5_failure
	if C.x5_entity_footstep_script_v2(q.provider.Handle, q.provider.Base, C.float(point[0]), C.float(point[1]), C.int32_t(index), &result, &failure) == 0 {
		return footstepResult{}, errors.New(C.GoString(&failure.text[0]))
	}
	return copyFootstep(result), q.check()
}

func copyFootstep(r C.x5_footstep_result) footstepResult {
	return footstepResult{script: int32(r.script), onMap: r.on_map != 0, x: int32(r.x), y: int32(r.y), terrain: C.GoString(r.terrain), feature: C.GoString(r.feature)}
}
