//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "unit_sub_queries.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

type unitSubQueries struct {
	group, plot uintptr
	provider    gamecore.Provider
	host        *services
	binding     *entityBinding
	body        *UnitBody
	unit        *UnitRef
	parent      bool
	ordinal     int
	art         uintptr
	sub         *unitSubRuntime
}

func (q unitSubQueries) check() error {
	if err := Check(q.provider); err != nil {
		return err
	}
	if q.host == nil || q.binding == nil || q.binding.Kind != UnitEntity || q.binding.Serial == 0 || q.binding.UnitBody != q.body || q.host.entities.bySDK[q.binding.sdk] == nil || q.host.entities.byHolder[q.host.entities.bySDK[q.binding.sdk]] != q.binding {
		return errors.New("UnitSub query outside its actual Entity allocation")
	}
	if q.body == nil {
		if !q.parent || q.unit == nil || q.sub != nil {
			return errors.New("Unit Parent query lacks its observed pre-BODY SDK identity")
		}
		return nil
	}
	if q.body.Generation == 0 || q.binding.Serial != q.body.Serial || (!q.parent && (q.ordinal < 0 || q.ordinal >= len(q.body.Members))) {
		return errors.New("UnitSub query outside its current full body/member lifetime")
	}
	if runtime := q.body.runtime; runtime != nil && (runtime.retired || runtime.retiring || runtime.incarnation != q.host.render.epoch || !q.host.render.live || runtime.serial != q.body.Serial || runtime.generation != q.body.Generation) {
		return errors.New("UnitSub query outside its renderer incarnation/physical runtime lifetime")
	}

	if q.sub != nil {
		runtime := q.body.runtime
		if runtime == nil || q.sub.owner != runtime || q.ordinal < 0 {
			return errors.New("UnitSub query replaced its physical Sub during callback")
		}
		appended := q.ordinal < len(runtime.subs) && runtime.subs[q.ordinal] == q.sub
		pending := runtime.pending == q.sub && q.ordinal == len(runtime.subs)
		if !appended && !pending {
			return errors.New("UnitSub query replaced its physical Sub during callback")
		}
	}
	return nil
}
func (q unitSubQueries) owner() C.x5_unit_query_owner {
	var unit UnitRef
	if q.body != nil {
		unit = q.body.Unit
	} else {
		unit = *q.unit
	}
	return C.x5_unit_query_owner{sdk: C.uintptr_t(q.binding.sdk), art: C.uintptr_t(q.art), selection: C.uintptr_t(uintptr(q.host.group)), group: C.uintptr_t(q.group), plot: C.uintptr_t(q.plot), player: C.int32_t(unit.Owner), unit: C.int32_t(unit.ID)}
}

type unitQueryScratch struct {
	value   C.x5_unit_query_value
	failure C.x5_failure
}

func (h *services) takeUnitQuery() *unitQueryScratch {
	scratch := h.idleUnitQuery
	h.idleUnitQuery = nil
	if scratch == nil {
		scratch = new(unitQueryScratch)
	}
	return scratch
}
func (h *services) releaseUnitQuery(scratch *unitQueryScratch) {
	scratch.value = C.x5_unit_query_value{}
	scratch.failure.text[0] = 0
	h.idleUnitQuery = scratch
}

func (q unitSubQueries) scalar(op, param int32) (C.x5_unit_query_value, error) {
	if err := q.check(); err != nil {
		return C.x5_unit_query_value{}, err
	}
	scratch := q.host.takeUnitQuery()
	defer q.host.releaseUnitQuery(scratch)
	if C.x5_unit_query_v1(q.provider.Handle, q.provider.Base, q.owner(), C.int32_t(op), C.int32_t(param), &scratch.value, &scratch.failure) == 0 {
		return scratch.value, errors.New(C.GoString(&scratch.failure.text[0]))
	}
	return scratch.value, Check(q.provider)
}
func (q unitSubQueries) integer(op, param int32) (int32, error) {
	value, err := q.scalar(op, param)
	return int32(value.integer), err
}
func (q unitSubQueries) PathEntries(path int32) ([]presentation.UnitPathEntry, error) {
	if err := q.check(); err != nil {
		return nil, err
	}
	var source C.x5_unit_path_entries
	var failure C.x5_failure
	if C.x5_unit_path_entries_v1(q.provider.Handle, q.provider.Base, q.owner(), C.int32_t(path), &source, &failure) == 0 {
		return nil, errors.New(C.GoString(&failure.text[0]))
	}
	defer C.x5_unit_path_entries_drop(source.storage)
	if err := Check(q.provider); err != nil {
		return nil, err
	}
	out := make([]presentation.UnitPathEntry, int(source.count))
	for i, row := range unsafe.Slice(source.entries, len(out)) {
		out[i] = presentation.UnitPathEntry{Code: int32(row.code), Parameter: float32(row.parameter)}
	}
	return out, nil
}
func (q unitSubQueries) PathMission(path int32) (bool, error) {
	value, err := q.integer(C.X5_UQ_PATH_MISSION, path)
	return value != 0, err
}
func (q unitSubQueries) CategoryBase(category int32) (int32, error) {
	return q.integer(C.X5_UQ_CATEGORY_BASE, category)
}
func (q unitSubQueries) CategoryDefault(category int32) (int32, error) {
	return q.integer(C.X5_UQ_CATEGORY_DEFAULT, category)
}
func (q unitSubQueries) RandomFloat() (float32, error) {
	value, err := q.scalar(C.X5_UQ_RANDOM, 0)
	return float32(value.real), err
}
func (q unitSubQueries) IsRanged() (bool, error) {
	value, err := q.integer(C.X5_UQ_RANGED, 0)
	return value != 0, err
}
func (q unitSubQueries) DamageStates() (int32, error) { return q.integer(C.X5_UQ_DAMAGE_STATES, 0) }
func (q unitSubQueries) DamageFraction() (float64, error) {
	if err := q.check(); err != nil {
		return 0, err
	}
	if override := q.binding.unitDamageOverride; unitDamageOverrideActive(override) {
		return float64(override), nil
	}
	damage, err := q.integer(C.X5_UQ_DAMAGE, 0)
	if err != nil {
		return 0, err
	}
	numerator := float32(damage)
	maximum, err := q.integer(C.X5_UQ_MAX_HP, 0)
	if err != nil {
		return 0, err
	}
	if maximum <= 0 || damage < 0 || damage > maximum {
		return 0, fmt.Errorf("Unit damage outside current source range: %d/%d", damage, maximum)
	}
	return pc24.Div(float64(numerator), float64(maximum)), nil
}
func (q unitSubQueries) TextCallbackDisabled() (bool, error) {
	if err := q.check(); err != nil {
		return false, err
	}
	if q.host.entities.unitTextDisabled == nil {
		return false, errors.New("Unit text callback singleton was not constructed")
	}
	return *q.host.entities.unitTextDisabled, nil
}
func (q unitSubQueries) pageMax() (int32, error) { return q.integer(C.X5_UQ_PAGE_MAX, 0) }
func (q unitSubQueries) missionEvent(mission int32) (int32, error) {
	return q.integer(C.X5_UQ_MISSION_EVENT, mission)
}
func (q unitSubQueries) eventPath(event int32) (int32, error) {
	return q.integer(C.X5_UQ_EVENT_PATH, event)
}
func (q unitSubQueries) layers() ([]int32, error) {
	if err := q.check(); err != nil {
		return nil, err
	}
	var source C.x5_unit_path_ids
	var failure C.x5_failure
	if C.x5_unit_path_ids_v1(q.provider.Handle, q.provider.Base, q.owner(), &source, &failure) == 0 {
		return nil, errors.New(C.GoString(&failure.text[0]))
	}
	defer C.x5_unit_path_ids_drop(source.storage)
	if err := Check(q.provider); err != nil {
		return nil, err
	}
	out := make([]int32, int(source.count))
	for i, value := range unsafe.Slice(source.values, len(out)) {
		out[i] = int32(value)
	}
	return out, nil
}

type unitSubArt struct {
	identity                                         uintptr
	nif, shader, kfm, tag, shadow, shadowNode, trail string
	scale, shadowScale, trailWidth, bankRate         float32
	domain, leader                                   int32
	mech, actAsLand, actAsAir                        bool
}

func (q unitSubQueries) artSource(group int) (unitSubArt, error) {
	var result unitSubArt
	if err := q.check(); err != nil {
		return result, err
	}
	var source C.x5_unit_sub_art
	var failure C.x5_failure
	if C.x5_unit_sub_art_v1(q.provider.Handle, q.provider.Base, q.owner(), C.int32_t(group), &source, &failure) == 0 {
		return result, errors.New(C.GoString(&failure.text[0]))
	}
	if err := Check(q.provider); err != nil {
		return result, err
	}
	result.identity = uintptr(source.art)
	for _, field := range []struct {
		from *C.char
		to   *string
	}{
		{source.nif, &result.nif}, {source.shader, &result.shader}, {source.kfm, &result.kfm}, {source.tag, &result.tag},
		{source.shadow, &result.shadow}, {source.shadow_node, &result.shadowNode}, {source.trail, &result.trail},
	} {
		value, err := q.host.codePage.Decode([]byte(C.GoString(field.from)))
		if err != nil {
			return result, err
		}
		*field.to = value
	}
	result.scale, result.shadowScale, result.trailWidth = float32(source.scale), float32(source.shadow_scale), float32(source.trail_width)
	result.bankRate = float32(source.bank_rate)
	result.domain, result.leader = int32(source.domain), int32(source.leader)
	result.mech, result.actAsLand, result.actAsAir = source.mech != 0, source.act_as_land != 0, source.act_as_air != 0
	return result, nil
}

type unitSubVisual struct {
	visualOwner, playerColor, primary, secondary int32
	primaryRGBA, secondaryRGBA                   [4]float32
	decal                                        string
}

func (q unitSubQueries) visualSource() (unitSubVisual, error) {
	var result unitSubVisual
	if err := q.check(); err != nil {
		return result, err
	}
	var raw C.x5_unit_visual
	var failure C.x5_failure
	if C.x5_unit_visual_v1(q.provider.Handle, q.provider.Base, q.owner(), &raw, &failure) == 0 {
		return result, errors.New(C.GoString(&failure.text[0]))
	}
	defer C.x5_unit_visual_drop(raw.storage)
	if err := Check(q.provider); err != nil {
		return result, err
	}
	result.visualOwner, result.playerColor = int32(raw.visual_owner), int32(raw.player_color)
	result.primary, result.secondary = int32(raw.primary), int32(raw.secondary)
	for i := range result.primaryRGBA {
		result.primaryRGBA[i], result.secondaryRGBA[i] = float32(raw.primary_rgba[i]), float32(raw.secondary_rgba[i])
		if !unitSubFinite(result.primaryRGBA[i]) || !unitSubFinite(result.secondaryRGBA[i]) {
			return result, errors.New("nonfinite current Unit visual color")
		}
	}
	var err error
	result.decal, err = wideText(raw.decal, raw.decal_length)
	return result, err
}

func (q unitSubQueries) footstepName(index int32) (string, error) {
	if err := q.check(); err != nil {
		return "", err
	}
	var name *C.char
	var failure C.x5_failure
	if C.x5_unit_footstep_name_v1(q.provider.Handle, q.provider.Base, q.owner(), C.int32_t(index), &name, &failure) == 0 {
		return "", errors.New(C.GoString(&failure.text[0]))
	}
	if err := Check(q.provider); err != nil {
		return "", err
	}
	return q.host.codePage.Decode([]byte(C.GoString(name)))
}
func (q unitSubQueries) footstepScript(point [3]float32, index int32) (footstepResult, error) {
	if err := q.check(); err != nil {
		return footstepResult{}, err
	}
	var result C.x5_footstep_result
	var failure C.x5_failure
	if C.x5_unit_footstep_script_v2(q.provider.Handle, q.provider.Base, q.owner(), C.float(point[0]), C.float(point[1]), C.int32_t(index), &result, &failure) == 0 {
		return footstepResult{}, errors.New(C.GoString(&failure.text[0]))
	}
	return copyFootstep(result), Check(q.provider)
}

func (q unitSubQueries) plotVisible() (bool, error) {
	v, e := q.integer(C.X5_UQ_PLOT_VISIBLE, 0)
	return v != 0, e
}
func (q unitSubQueries) invisible() (bool, error) {
	v, e := q.integer(C.X5_UQ_INVISIBLE, 0)
	return v != 0, e
}
func (q unitSubQueries) center() (bool, error) {
	v, e := q.integer(C.X5_UQ_CENTER, 0)
	return v != 0, e
}
func (q unitSubQueries) plotFighting() (bool, error) {
	v, e := q.integer(C.X5_UQ_PLOT_FIGHT, 0)
	return v != 0, e
}
func (q unitSubQueries) selectionLimit() (int32, error) { return q.integer(C.X5_UQ_SELECTION_LIMIT, 0) }
func (q unitSubQueries) selectionIndex(limit int32) (int32, error) {
	return q.integer(C.X5_UQ_SELECTION_INDEX, limit)
}
func (q unitSubQueries) fighting() (bool, error) {
	v, e := q.integer(C.X5_UQ_FIGHT, 0)
	return v != 0, e
}
func (q unitSubQueries) renderAlways() (bool, error) {
	v, e := q.integer(C.X5_UQ_RENDER_ALWAYS, 0)
	return v != 0, e
}
func (q unitSubQueries) attacking() (bool, error) {
	v, err := q.integer(C.X5_UQ_ATTACKING, 0)
	return v != 0, err
}
func (q unitSubQueries) suicide() (bool, error) {
	v, err := q.integer(C.X5_UQ_SUICIDE, 0)
	return v != 0, err
}
func (q unitSubQueries) bestDefender() (missionUnit, error) {
	v, err := q.scalar(C.X5_UQ_PLOT_BEST_DEFENDER, 0)
	if err != nil || v.pointer == 0 {
		return missionUnit{}, err
	}
	b := q.host.entities.byHolder[v.entity]
	if b == nil || b.Kind != UnitEntity || b.sdk != uintptr(v.pointer) || b.Serial == 0 || q.host.entities.bySDK[b.sdk] != v.entity {
		return missionUnit{}, errors.New("Air reaction lost its SDK defender entity")
	}
	return missionUnit{sdk: b.sdk, serial: b.Serial}, nil
}
func (q unitSubQueries) combatUnit() (bool, error) {
	v, e := q.integer(C.X5_UQ_COMBAT_UNIT, 0)
	return v != 0, e
}
func (q unitSubQueries) combatTimer() (int32, error)   { return q.integer(C.X5_UQ_COMBAT_TIMER, 0) }
func (q unitSubQueries) subAlive() (int32, error)      { return q.integer(C.X5_UQ_SUB_ALIVE, 0) }
func (q unitSubQueries) groupSize() (int32, error)     { return q.integer(C.X5_UQ_GROUP_SIZE, 0) }
func (q unitSubQueries) domain() (int32, error)        { return q.integer(C.X5_UQ_DOMAIN, 0) }
func (q unitSubQueries) footstepCount() (int32, error) { return q.integer(C.X5_UQ_FOOTSTEP_COUNT, 0) }

func (q unitSubQueries) primaryColor() (nap.UnitPrimaryColor, error) {
	if err := q.check(); err != nil {
		return nap.UnitPrimaryColor{}, err
	}
	var raw C.x5_unit_visual
	var failure C.x5_failure
	if C.x5_unit_primary_v1(q.provider.Handle, q.provider.Base, q.owner(), &raw, &failure) == 0 {
		return nap.UnitPrimaryColor{}, errors.New(C.GoString(&failure.text[0]))
	}
	if err := Check(q.provider); err != nil {
		return nap.UnitPrimaryColor{}, err
	}
	return nap.ObserveUnitPrimaryColor(int(raw.visual_owner), int(raw.player_color), int(raw.primary), [4]float32{float32(raw.primary_rgba[0]), float32(raw.primary_rgba[1]), float32(raw.primary_rgba[2]), float32(raw.primary_rgba[3])})
}

func unitSDKIdentity(p gamecore.Provider, sdk uintptr) (UnitRef, error) {
	var owner, id C.int32_t
	var failure C.x5_failure
	if err := Check(p); err != nil {
		return UnitRef{}, err
	}
	if C.x5_unit_identity_v1(p.Handle, p.Base, C.uintptr_t(sdk), &owner, &id, &failure) == 0 {
		return UnitRef{}, errors.New(C.GoString(&failure.text[0]))
	}
	return UnitRef{int(owner), int(id)}, Check(p)
}
func (q unitSubQueries) real(op, param int32) (float32, error) {
	v, err := q.scalar(op, param)
	return float32(v.real), err
}
func (q unitSubQueries) plotAt(x, y int) (unitSubQueries, error) {
	if err := q.check(); err != nil {
		return q, err
	}
	var plot C.uintptr_t
	var failure C.x5_failure
	if C.x5_unit_plot_at_v1(q.provider.Handle, q.provider.Base, q.owner(), C.int32_t(x), C.int32_t(y), &plot, &failure) == 0 {
		return q, errors.New(C.GoString(&failure.text[0]))
	}
	q.plot = uintptr(plot)
	return q, Check(q.provider)
}
func (q unitSubQueries) currentPlot() (unitSubQueries, error) {
	v, err := q.scalar(C.X5_UQ_PLOT_POINTER, 0)
	q.plot = uintptr(v.pointer)
	return q, err
}
func (q unitSubQueries) currentGroup() (unitSubQueries, error) {
	v, err := q.scalar(C.X5_UQ_GROUP_POINTER, 0)
	q.group = uintptr(v.pointer)
	return q, err
}
func (q unitSubQueries) formationType() (string, error) {
	v, err := q.scalar(C.X5_UQ_FORMATION_TYPE, 0)
	if err != nil {
		return "", err
	}
	return q.host.codePage.Decode([]byte(C.GoString(v.text)))
}
func (q unitSubQueries) renderPriority(kind, group int32) (int32, error) {
	if err := q.check(); err != nil {
		return 0, err
	}
	scratch := q.host.takeUnitQuery()
	defer q.host.releaseUnitQuery(scratch)
	if C.x5_unit_render_priority_v1(q.provider.Handle, q.provider.Base, q.owner(), C.int32_t(kind), C.int32_t(group), &scratch.value.integer, &scratch.failure) == 0 {
		return 0, errors.New(C.GoString(&scratch.failure.text[0]))
	}
	return int32(scratch.value.integer), Check(q.provider)
}

func (q unitSubQueries) groupDefinitions() (int32, error) { return q.integer(C.X5_UQ_GROUP_DEFS, 0) }
func (q unitSubQueries) groupRequired(group int32) (int32, error) {
	return q.integer(C.X5_UQ_GROUP_REQUIRED, group)
}
func (q unitSubQueries) waiting() (bool, error) {
	v, e := q.integer(C.X5_UQ_WAITING, 0)
	return v != 0, e
}
func (q unitSubQueries) buildType() (int32, error) { return q.integer(C.X5_UQ_BUILD_TYPE, 0) }
func (q unitSubQueries) buildMission(build int32) (int32, error) {
	return q.integer(C.X5_UQ_BUILD_MISSION, build)
}
func (q unitSubQueries) buildEvent(build int32) (int32, error) {
	return q.integer(C.X5_UQ_BUILD_EVENT, build)
}
func (q unitSubQueries) groupIndex(limit int32) (int32, error) {
	return q.integer(C.X5_UQ_GROUP_INDEX, limit)
}
func (q unitSubQueries) selectionCount() (int32, error) { return q.integer(C.X5_UQ_SELECTION_COUNT, 0) }
func (q unitSubQueries) plotCoordinates() ([2]int, error) {
	v, e := q.scalar(C.X5_UQ_PLOT_COORDS, 0)
	return [2]int{int(v.coords[0]), int(v.coords[1])}, e
}
func (q unitSubQueries) plotPoint() ([3]float32, error) {
	v, e := q.scalar(C.X5_UQ_PLOT_POINT, 0)
	return [3]float32{float32(v.point[0]), float32(v.point[1]), float32(v.point[2])}, e
}
func (q unitSubQueries) plotPointX() (float32, error) { return q.real(C.X5_UQ_PLOT_POINT_X, 0) }
func (q unitSubQueries) plotPointY() (float32, error) { return q.real(C.X5_UQ_PLOT_POINT_Y, 0) }
func (q unitSubQueries) plotSize() (float32, error)   { return q.real(C.X5_UQ_PLOT_SIZE, 0) }
func (q unitSubQueries) facing() (int32, error)       { return q.integer(C.X5_UQ_FACING, 0) }
func (q unitSubQueries) directionAngle(direction int32) (float32, error) {
	return q.real(C.X5_UQ_DIRECTION_ANGLE, direction)
}
func (q unitSubQueries) spacing() (float32, error)        { return q.real(C.X5_UQ_SPACING, 0) }
func (q unitSubQueries) animationSpeed() (float32, error) { return q.real(C.X5_UQ_SPEED, 0) }
func (q unitSubQueries) animationPad() (float32, error)   { return q.real(C.X5_UQ_PAD, 0) }
func (q unitSubQueries) quickMoves() (bool, error) {
	v, e := q.integer(C.X5_UQ_QUICK, 0)
	return v != 0, e
}

func (q unitSubQueries) runEnd() (int32, error)  { return q.integer(C.X5_UQ_RUN_END, 0) }
func (q unitSubQueries) runLoop() (int32, error) { return q.integer(C.X5_UQ_RUN_LOOP, 0) }

func (q unitSubQueries) mapWrapX() (bool, error) {
	value, err := q.integer(C.X5_UQ_MAP_WRAP_X, 0)
	return value != 0, err
}
func (q unitSubQueries) mapWrapY() (bool, error) {
	value, err := q.integer(C.X5_UQ_MAP_WRAP_Y, 0)
	return value != 0, err
}
func (q unitSubQueries) mapWidth() (int32, error)  { return q.integer(C.X5_UQ_MAP_WIDTH, 0) }
func (q unitSubQueries) mapHeight() (int32, error) { return q.integer(C.X5_UQ_MAP_HEIGHT, 0) }

func (q unitSubQueries) currentFlag() (unsafe.Pointer, error) {
	value, err := q.scalar(C.X5_UQ_FLAG, 0)
	return value.entity, err
}

func (q unitSubQueries) combatOpponent() (unitSubQueries, error) {
	value, err := q.scalar(C.X5_UQ_COMBAT_UNIT, 0)
	if err != nil {
		return unitSubQueries{}, err
	}
	if value.pointer == 0 || value.entity == nil {
		return unitSubQueries{}, errors.New("BEGIN_COMBAT reached a null combat Unit/Entity")
	}
	binding := q.host.entities.byHolder[value.entity]
	if binding == nil || binding.Kind != UnitEntity || binding.sdk != uintptr(value.pointer) {
		return unitSubQueries{}, errors.New("BEGIN_COMBAT opponent has no matching physical Entity")
	}
	return q.host.unitParentQueries(q.provider, binding)
}
func (q unitSubQueries) estimateDirection(other unitSubQueries) (int32, error) {
	if err := q.check(); err != nil {
		return 0, err
	}
	if err := other.check(); err != nil {
		return 0, err
	}
	var out C.int32_t
	var failure C.x5_failure
	if C.x5_unit_direction_v1(q.provider.Handle, q.provider.Base, q.owner(), C.uintptr_t(other.plot), &out, &failure) == 0 {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}
	return int32(out), Check(q.provider)
}
func (q unitSubQueries) artActAsRanged() (bool, error) {
	v, e := q.integer(C.X5_UQ_ART_RANGED, 0)
	return v != 0, e
}
func (q unitSubQueries) artCombatExempt() (bool, error) {
	v, e := q.integer(C.X5_UQ_COMBAT_EXEMPT, 0)
	return v != 0, e
}
func (q unitSubQueries) artExchangeAngle() (float32, error) { return q.real(C.X5_UQ_EXCHANGE_ANGLE, 0) }
func (q unitSubQueries) isDead() (bool, error)              { v, e := q.integer(C.X5_UQ_DEAD, 0); return v != 0, e }

func (q unitSubQueries) belowWater() (bool, error) {
	value, err := q.integer(C.X5_UQ_BELOW_WATER, 0)
	return value != 0, err
}

func (q unitSubQueries) maximumHitPoints() (int32, error) { return q.integer(C.X5_UQ_MAX_HP, 0) }
func (q unitSubQueries) canFight() (bool, error) {
	value, err := q.integer(C.X5_UQ_CAN_FIGHT, 0)
	return value != 0, err
}
func (q unitSubQueries) battleDistance() (float32, error) { return q.real(C.X5_UQ_BATTLE_DISTANCE, 0) }
func (q unitSubQueries) rangedDeathTime() (float32, error) {
	return q.real(C.X5_UQ_RANGED_DEATH_TIME, 0)
}
func (q unitSubQueries) plotX() (int32, error) { return q.integer(C.X5_UQ_PLOT_X, 0) }
func (q unitSubQueries) plotY() (int32, error) { return q.integer(C.X5_UQ_PLOT_Y, 0) }
func (q unitSubQueries) xyDirection(x, y int32) (int32, error) {
	if err := q.check(); err != nil {
		return 0, err
	}
	var value C.int32_t
	var failure C.x5_failure
	if C.x5_unit_xy_direction_v1(q.provider.Handle, q.provider.Base, q.owner(), C.int32_t(x), C.int32_t(y), &value, &failure) == 0 {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}
	return int32(value), Check(q.provider)
}

func (q unitSubQueries) cardinalDirection(direction int32) (bool, error) {
	v, e := q.integer(C.X5_UQ_CARDINAL, direction)
	return v != 0, e
}

func (q unitSubQueries) trailWidth() (float32, error)     { return q.real(C.X5_UQ_TRAIL_WIDTH, 0) }
func (q unitSubQueries) trailTaper() (float32, error)     { return q.real(C.X5_UQ_TRAIL_TAPER, 0) }
func (q unitSubQueries) trailLength() (float32, error)    { return q.real(C.X5_UQ_TRAIL_LENGTH, 0) }
func (q unitSubQueries) trailFadeStart() (float32, error) { return q.real(C.X5_UQ_TRAIL_FADE_START, 0) }
func (q unitSubQueries) trailFadeFalloff() (float32, error) {
	return q.real(C.X5_UQ_TRAIL_FADE_FALLOFF, 0)
}
func (q unitSubQueries) trailTexture() (string, error) {
	value, err := q.scalar(C.X5_UQ_TRAIL_TEXTURE, 0)
	if err != nil {
		return "", err
	}
	return q.host.codePage.Decode([]byte(C.GoString(value.text)))
}

func (q unitSubQueries) projectileAttachName() (string, error) {
	value, err := q.scalar(C.X5_UQ_ART_SHADOW_ATTACH_NODE, 0)
	if err != nil {
		return "", err
	}
	if value.text == nil {
		return "", errors.New("projectile target ArtInfo returned NULL attach name")
	}
	return q.host.codePage.Decode([]byte(C.GoString(value.text)))
}

func (q unitSubQueries) projectileVisualTeam() (int32, error) {
	return q.integer(C.X5_UQ_VISUAL_TEAM, 0)
}

func (q unitSubQueries) patrolSound() (int32, error) {
	return q.integer(C.X5_UQ_PATROL_SOUND, 0)
}
