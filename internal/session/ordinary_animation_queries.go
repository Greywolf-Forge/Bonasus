//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "unit_sub_queries.h"
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type ordinaryAnimationQueries struct {
	provider  gamecore.Provider
	host      *services
	model     *ordinaryEffectModel
	animation *ordinaryEffectAnimation
}

func (q ordinaryAnimationQueries) check() error {
	if err := Check(q.provider); err != nil {
		return err
	}
	a := q.animation
	if q.host == nil || activeClient.Load().host != q.host || q.model == nil || q.model.animation != a || a == nil || a.wrapper == nil || a.context == nil || a.context.vm == nil || a.context.association.source != q.model || a.context.association.wrapper != a.wrapper || a.context.vm.CurrentAnimationWrapper != a.wrapper {
		return errors.New("ordinary animation query lost its physical model/context/wrapper")
	}
	if q.model.retiring || q.model.retired || !q.host.render.live || q.host.render.epoch != a.incarnation || a.incarnation == 0 {
		return errors.New("ordinary animation query reached a retired renderer/model lifetime")
	}
	context, err := a.index.lookupActor(a.wrapper.Actor())
	if err != nil {
		return err
	}
	if context != &a.context.association {
		return errors.New("ordinary animation query lost its actual Actor association")
	}
	return nil
}

func (q ordinaryAnimationQueries) PathEntries(path int32) ([]presentation.UnitPathEntry, error) {
	if err := q.check(); err != nil {
		return nil, err
	}
	var source C.x5_unit_path_entries
	var failure C.x5_failure
	if C.x5_animation_path_entries_v1(q.provider.Handle, q.provider.Base, C.int32_t(path), &source, &failure) == 0 {
		return nil, errors.New(C.GoString(&failure.text[0]))
	}
	defer C.x5_unit_path_entries_drop(source.storage)
	if err := q.check(); err != nil {
		return nil, err
	}
	out := make([]presentation.UnitPathEntry, int(source.count))
	for i, row := range unsafe.Slice(source.entries, len(out)) {
		out[i] = presentation.UnitPathEntry{Code: int32(row.code), Parameter: float32(row.parameter)}
	}
	return out, nil
}
func (q ordinaryAnimationQueries) scalar(op, id int32) (C.x5_unit_query_value, error) {
	var value C.x5_unit_query_value
	if err := q.check(); err != nil {
		return value, err
	}
	var failure C.x5_failure
	if C.x5_animation_query_v1(q.provider.Handle, q.provider.Base, C.int32_t(op), C.int32_t(id), &value, &failure) == 0 {
		return value, errors.New(C.GoString(&failure.text[0]))
	}
	return value, q.check()
}
func (q ordinaryAnimationQueries) PathMission(path int32) (bool, error) {
	v, e := q.scalar(C.X5_UQ_PATH_MISSION, path)
	return v.integer != 0, e
}
func (q ordinaryAnimationQueries) CategoryBase(category int32) (int32, error) {
	v, e := q.scalar(C.X5_UQ_CATEGORY_BASE, category)
	return int32(v.integer), e
}
func (q ordinaryAnimationQueries) CategoryDefault(category int32) (int32, error) {
	v, e := q.scalar(C.X5_UQ_CATEGORY_DEFAULT, category)
	return int32(v.integer), e
}
func (q ordinaryAnimationQueries) RandomFloat() (float32, error) {
	v, e := q.scalar(C.X5_UQ_RANDOM, 0)
	return float32(v.real), e
}

func (q ordinaryAnimationQueries) IsRanged() (bool, error)      { return false, q.check() }
func (q ordinaryAnimationQueries) DamageStates() (int32, error) { return 0, q.check() }
func (q ordinaryAnimationQueries) DamageFraction() (float64, error) {
	return 0, &nap.UnsupportedCurrent{Operation: "BaseModel damage query reached past its source UnitSub RTTI miss"}
}
func (q ordinaryAnimationQueries) TextCallbackDisabled() (bool, error) {
	if err := q.check(); err != nil {
		return false, err
	}
	if q.host.entities.unitTextDisabled == nil {
		return false, errors.New("ordinary animation has no process TextKey receiver")
	}
	return *q.host.entities.unitTextDisabled, nil
}
