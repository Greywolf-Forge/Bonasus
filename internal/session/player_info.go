//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "player_info.h"
#include "entities.h"
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
	"errors"
	"unsafe"
)

type PlayerInfoPass struct {
	Visited, SetUp, DirtyUnits, DirtyCities, PendingCities uint64
	PendingCityFonts, CitiesWithEffects                    uint64
	GlobalClear                                            bool
}

func (s *PlayerInfoPass) observeCity(b *entityBinding) {
	if len(b.CityBody.Effects.Names) != 0 {
		s.CitiesWithEffects++
	}
	if b.cityFontPending {
		s.PendingCityFonts++
	}
	if b.cityFontPending || b.CityBody.Effects.NeedsCRT {
		s.PendingCities++
	}
}

func newUnitHealth(p gamecore.Provider) (*presentation.UnitHealthBar, error) {
	var layout C.x5_health_layout
	var f C.x5_failure
	if C.x5_health_constructor(p.Handle, p.Base, &layout, &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	return presentation.NewUnitHealthBar(int(layout.count), int(layout.attack), int(layout.defend), int(layout.dead), float32(layout.width))
}

func UpdatePlayerInfo(p gamecore.Provider, clearGlobals bool) error {
	if e := Check(p); e != nil {
		return e
	}
	client := activeClient.Load()
	h := client.host
	if !h.plots.live {
		return nil
	}
	writes := h.entities.infoDirtyWrites
	var f C.x5_failure
	h.entities.infoPass = PlayerInfoPass{}
	ok := C.x5_player_info_scan(p.Handle, p.Base, C.uintptr_t(client.token), &f)
	if e := Check(p); e != nil {
		return e
	}
	if ok == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	if clearGlobals {
		h.finishPlayerInfo(writes)
	}
	return nil
}

func (h *services) finishPlayerInfo(writes [2]uint64) {

	for i, rev := range writes {
		if h.entities.infoDirtyWrites[i] == rev {
			h.setDirty(int32(20+i), false)
		}
	}
	h.entities.infoPass.GlobalClear = !h.interfaceBits[20] && !h.interfaceBits[21]
}

//export x5_player_info_visit
func x5_player_info_visit(token C.uintptr_t, kind C.int, sdk, holder unsafe.Pointer, read *C.x5_player_info_read) C.int {
	h := entityHost(token)
	if h == nil {
		return -1
	}
	b := h.entities.byHolder[holder]
	if b == nil || b.sdk != uintptr(sdk) || b.Kind != EntityKind(kind) {
		h.fail(errors.New("SDK info list contains a foreign or retired entity"))
		return -1
	}
	stats := &h.entities.infoPass
	stats.Visited++
	if b.UnitBody == nil && b.CityBody == nil {
		return 1
	}
	stats.SetUp++
	client := activeClient.Load()
	p := client.provider
	if C.x5_player_local_dirty(p.Handle, p.Base, kind, sdk, 0, &read.value, &read.failure) == 0 {
		h.fail(errors.New(C.GoString(&read.failure.text[0])))
		return -1
	}
	bit := int32(21)
	if b.Kind == CityEntity {
		bit = 20
	}
	effectsOnly := read.value == 0 && !h.interfaceBits[bit] && !b.cityFontPending
	if effectsOnly && (b.CityBody == nil || !b.CityBody.Effects.NeedsCRT) {
		if b.CityBody != nil {
			stats.observeCity(b)
		}
		return 1
	}
	if b.Kind == CityEntity {
		if !effectsOnly {
			stats.DirtyCities++
		}
		e := h.updateCityInfo(p, b, holder, sdk, effectsOnly)
		if errors.Is(e, errCityBarGFCFont) {

			b.cityFontPending = true
			stats.observeCity(b)
			return 1
		}
		if e != nil {
			h.fail(e)
			return -1
		}
		stats.observeCity(b)
		if effectsOnly {
			return 1
		}
	} else {
		stats.DirtyUnits++
		if e := h.updateUnitHealth(p, b, sdk, read); e != nil {
			h.fail(e)
			return -1
		}
	}
	if h.entities.byHolder[holder] != b || b.sdk != uintptr(sdk) || (b.UnitBody == nil && b.CityBody == nil) {
		h.fail(errors.New("SDK entity retired during its info update"))
		return -1
	}
	if C.x5_player_local_dirty(p.Handle, p.Base, kind, sdk, 1, &read.value, &read.failure) == 0 {
		h.fail(errors.New(C.GoString(&read.failure.text[0])))
		return -1
	}
	return 1
}

type healthSource struct {
	p          gamecore.Provider
	unit, plot unsafe.Pointer
	read       *C.x5_player_info_read
	err        error
}

func (r *healthSource) value(op C.int) int {
	if r.err != nil {
		return 0
	}
	if C.x5_unit_info_value(r.p.Handle, r.p.Base, r.unit, r.plot, op, &r.read.value, &r.read.failure) == 0 {
		r.err = errors.New(C.GoString(&r.read.failure.text[0]))
		return 0
	}
	r.err = Check(r.p)
	return int(r.read.value)
}
func (r *healthSource) owner(op C.int) unsafe.Pointer {
	if r.err != nil {
		return nil
	}
	if C.x5_unit_info_owner(r.p.Handle, r.p.Base, r.unit, op, &r.read.object, &r.read.failure) == 0 {
		r.err = errors.New(C.GoString(&r.read.failure.text[0]))
		return nil
	}
	r.err = Check(r.p)
	return r.read.object
}
func (r *healthSource) strength(op C.int, plot, against unsafe.Pointer) float32 {
	if r.err != nil {
		return 0
	}
	if C.x5_unit_info_strength(r.p.Handle, r.p.Base, r.unit, plot, against, op, &r.read.strength, &r.read.failure) == 0 {
		r.err = errors.New(C.GoString(&r.read.failure.text[0]))
		return 0
	}
	return float32(r.read.strength)
}
func (h *services) updateUnitHealth(p gamecore.Provider, b *entityBinding, unit unsafe.Pointer, read *C.x5_player_info_read) error {

	if err := h.invalidateUnitIndicators(); err != nil {
		return err
	}
	previous := b.UnitBody
	src := healthSource{p: p, unit: unit, read: read}
	if src.value(C.X5_HEALTH_PLAYER) < 0 {
		return src.err
	}
	src.plot = src.owner(C.X5_HEALTH_PLOT)
	if src.plot == nil {
		return src.err
	}
	if previous.Health == nil {
		return errors.New("initialized SDK unit lacks its health bar")
	}
	next := *previous.Health
	attack := C.int(C.X5_HEALTH_FIGHT)
	air := src.value(C.X5_HEALTH_DOMAIN) != 0
	if air {
		attack = C.X5_HEALTH_AIR_ATTACK
	}
	switch {
	case src.value(attack) == 0, src.value(C.X5_HEALTH_OPTION) == 0, src.value(C.X5_HEALTH_DEBUG_CENTER) == 0, src.value(C.X5_HEALTH_CENTER) == 0, src.value(C.X5_HEALTH_FIGHTING) != 0, h.cityScreen, h.bareMapMode():
		next.Visible = false
	default:
		if runtime := previous.runtime; runtime != nil {
			mode, err := h.parentHealthDetailMode()
			if err != nil {
				return err
			}
			if mode == 1 {
				next.Visible = false
				break
			}

			if runtime.healthModel == nil {
				return errors.New("CURRENT health lacks its physical generated child")
			}
			if err = runtime.healthModel.SetVisible(true); err != nil {
				return err
			}
			next.Visible = true
		}
		against := src.owner(C.X5_HEALTH_OPPONENT)
		if against == nil && src.value(C.X5_HEALTH_ACTIVE_TEAM) != src.value(C.X5_HEALTH_VISUAL_TEAM) {
			against = src.owner(C.X5_HEALTH_HEAD)
		}
		var inputs presentation.HealthStrength
		if air {
			inputs.First = src.strength(C.X5_STRENGTH_AIR_CURRENT, nil, nil)
			inputs.Second = inputs.First
			inputs.Maximum = src.strength(C.X5_STRENGTH_AIR_MAX, nil, nil)
		} else if src.value(C.X5_HEALTH_ATTACKING) != 0 {
			inputs.First = src.strength(C.X5_STRENGTH_CURRENT, nil, nil)
			inputs.Second = inputs.First
			inputs.Maximum = src.strength(C.X5_STRENGTH_MAX, nil, nil)
		} else {
			inputs.First = src.strength(C.X5_STRENGTH_CURRENT, nil, against)
			inputs.Second = src.strength(C.X5_STRENGTH_CURRENT, src.owner(C.X5_HEALTH_PLOT), against)
			inputs.Maximum = src.strength(C.X5_STRENGTH_MAX, src.owner(C.X5_HEALTH_PLOT), against)
		}
		inputs.DefineWidth = src.strength(C.X5_STRENGTH_WIDTH, nil, nil)
		inputs.Modifier = src.strength(C.X5_STRENGTH_MODIFIER, nil, nil)
		inputs.Dead = src.value(C.X5_HEALTH_DEAD) != 0
		inputs.WidthModifier = src.strength(C.X5_STRENGTH_MODIFIER, nil, nil)
		inputs.MaxHP = int32(src.value(C.X5_HEALTH_HP))
		inputs.Damage = int32(src.value(C.X5_HEALTH_DAMAGE))
		inputs.Defending = src.value(C.X5_HEALTH_DEFENDING) != 0
		inputs.Selected = b.Selected
		if src.err != nil {
			return src.err
		}
		var e error
		next, e = next.Update(inputs)
		if e != nil {
			return e
		}
	}
	if src.err != nil {
		return src.err
	}
	if b.UnitBody != previous {
		return errors.New("SDK unit body retired during its health update")
	}
	if previous.runtime != nil {
		if err := updateUnitParentHealthStreams(previous.runtime.healthModel, &next); err != nil {
			return err
		}
	}
	if *previous.Health != next {
		body := *previous
		body.Health = &next
		b.UnitBody = &body
		h.entities.visualRevision++
	}
	return nil
}
