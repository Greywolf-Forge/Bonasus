//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include <stdlib.h>
#include "diplomacy_opening.h"
*/
import "C"

import (
	"errors"
	"math"
	"unsafe"

	"bonasusx5/internal/gamecore"
)

type sdkDiplomacyOpening struct {
	p     gamecore.Provider
	owner *services
}

func (s sdkDiplomacyOpening) check() error {
	h, err := postMenuOwner(s.p)
	if err != nil {
		return err
	}
	if h != s.owner {
		return errors.New("diplomacy opening changed SDK owner")
	}
	return nil
}
func (s sdkDiplomacyOpening) result(ok C.int, f *C.x5_failure) error {
	if ok == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	return Check(s.p)
}
func openingSigned(value int) (C.int32_t, error) {
	if value < math.MinInt32 || value > math.MaxInt32 {
		return 0, errors.New("diplomacy opening operand outside signed32")
	}
	return C.int32_t(value), nil
}
func (s sdkDiplomacyOpening) activePlayer() (int, error) {
	if err := s.check(); err != nil {
		return 0, err
	}
	var out C.int32_t
	var f C.x5_failure
	err := s.result(C.x5_diplo_open_active_v1(s.p.Handle, s.p.Base, &out, &f), &f)
	return int(out), err
}
func (s sdkDiplomacyOpening) player(id int) (unsafe.Pointer, error) {
	if err := s.check(); err != nil {
		return nil, err
	}
	value, err := openingSigned(id)
	if err != nil {
		return nil, err
	}
	var out unsafe.Pointer
	var f C.x5_failure
	err = s.result(C.x5_diplo_open_player_v1(s.p.Handle, s.p.Base, value, &out, &f), &f)
	return out, err
}
func (s sdkDiplomacyOpening) playerQuery(op C.int32_t, player unsafe.Pointer, other int) (int, error) {
	if err := s.check(); err != nil {
		return 0, err
	}
	value, err := openingSigned(other)
	if err != nil {
		return 0, err
	}
	var out C.int32_t
	var f C.x5_failure
	err = s.result(C.x5_diplo_open_player_query_v1(s.p.Handle, s.p.Base, op, player, value, &out, &f), &f)
	return int(out), err
}
func (s sdkDiplomacyOpening) canContact(p unsafe.Pointer, other int) (bool, error) {
	v, e := s.playerQuery(C.X5_DIPLO_OPEN_CONTACT, p, other)
	return v != 0, e
}
func (s sdkDiplomacyOpening) greeting(p unsafe.Pointer, other int) (int, error) {
	return s.playerQuery(C.X5_DIPLO_OPEN_GREETING, p, other)
}
func (s sdkDiplomacyOpening) playerTeam(p unsafe.Pointer) (int, error) {
	return s.playerQuery(C.X5_DIPLO_OPEN_TEAM, p, 0)
}
func (s sdkDiplomacyOpening) willing(p unsafe.Pointer, other int) (bool, error) {
	v, e := s.playerQuery(C.X5_DIPLO_OPEN_WILLING, p, other)
	return v != 0, e
}
func (s sdkDiplomacyOpening) teamQuery(op C.int32_t, first, second int) (bool, error) {
	if err := s.check(); err != nil {
		return false, err
	}
	a, err := openingSigned(first)
	if err != nil {
		return false, err
	}
	b, err := openingSigned(second)
	if err != nil {
		return false, err
	}
	var out C.int32_t
	var f C.x5_failure
	err = s.result(C.x5_diplo_open_team_query_v1(s.p.Handle, s.p.Base, op, a, b, &out, &f), &f)
	return out != 0, err
}
func (s sdkDiplomacyOpening) canDeclareWar(first, second int) (bool, error) {
	return s.teamQuery(C.X5_DIPLO_OPEN_CAN_DECLARE, first, second)
}
func (s sdkDiplomacyOpening) teamsAtWar(first, second int) (bool, error) {
	return s.teamQuery(C.X5_DIPLO_OPEN_AT_WAR, first, second)
}
func (s sdkDiplomacyOpening) canTrade(player unsafe.Pointer, other int, item TradeItem) (bool, error) {
	if err := s.check(); err != nil {
		return false, err
	}
	o, err := openingSigned(other)
	if err != nil {
		return false, err
	}
	i, err := openingSigned(item.Item)
	if err != nil {
		return false, err
	}
	d, err := openingSigned(item.Data)
	if err != nil {
		return false, err
	}
	row := C.x5_trade_row_v1{item: i, data: d}
	if item.Offering {
		row.offering = 1
	}
	if item.Hidden {
		row.hidden = 1
	}
	var out C.int32_t
	var f C.x5_failure
	err = s.result(C.x5_diplo_open_trade_v1(s.p.Handle, s.p.Base, player, o, row, &out, &f), &f)
	return out != 0, err
}
func (s sdkDiplomacyOpening) infoType(key string) (int, error) {
	if err := s.check(); err != nil {
		return 0, err
	}
	raw := C.CString(key)
	defer C.free(unsafe.Pointer(raw))
	var out C.int32_t
	var f C.x5_failure
	err := s.result(C.x5_diplo_open_type_v1(s.p.Handle, s.p.Base, raw, &out, &f), &f)
	return int(out), err
}

func DeclareDiplomacyWar(p gamecore.Provider, q DiplomacyRequest) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	if h.diploScreen == nil {
		return errors.New("war reply outside diplomacy")
	}
	v := h.diploScreen.latest.Load()
	if v == nil || !v.open || v.counterpart != q.Who {
		return errors.New("stale diplomacy partner")
	}
	s := sdkDiplomacyOpening{p, h}
	active, e := s.activePlayer()
	if e != nil {
		return e
	}
	if active != q.Active {
		return errors.New("stale diplomacy player")
	}
	team := func(id int) (int, error) {
		actor, e := s.player(id)
		if e != nil {
			return 0, e
		}
		return s.playerTeam(actor)
	}
	ours, e := team(active)
	if e != nil {
		return e
	}
	rival, e := team(q.Who)
	if e != nil {
		return e
	}
	ok, e := s.canDeclareWar(ours, rival)
	if e != nil {
		return e
	}
	if !ok {
		return errors.New("GameCore refused diplomacy war reply")
	}
	var f C.x5_failure
	return s.result(C.x5_diplo_declare_war_v1(p.Handle, p.Base, C.int32_t(rival), &f), &f)
}

func FirstContact(p gamecore.Provider, q DiplomacyRequest) (bool, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return false, e
	}
	id, e := (sdkDiplomacyOpening{p, h}).infoType("AI_DIPLOCOMMENT_FIRST_CONTACT")
	return id >= 0 && id == q.Comment, e
}
