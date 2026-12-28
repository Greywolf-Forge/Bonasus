//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "diplomacy_war.h"
*/
import "C"

import (
	"unsafe"

	"bonasusx5/internal/gamecore"
)

func DiplomacyAtWar(p gamecore.Provider, counterpart int) (bool, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return false, err
	}
	q := sdkDiplomacyWar{sdkDiplomacyOpening{p: p, owner: h}}
	return diplomacyAtWar(q, counterpart)
}

type diplomacyWarQueries interface {
	player(int) (unsafe.Pointer, error)
	playerTeam(unsafe.Pointer) (int, error)
	activeTeam() (int, error)
	teamsAtWar(int, int) (bool, error)
}

func diplomacyAtWar(q diplomacyWarQueries, counterpart int) (bool, error) {
	other, err := q.player(counterpart)
	if err != nil {
		return false, err
	}
	otherTeam, err := q.playerTeam(other)
	if err != nil {
		return false, err
	}
	activeTeam, err := q.activeTeam()
	if err != nil {
		return false, err
	}
	return q.teamsAtWar(activeTeam, otherTeam)
}

type sdkDiplomacyWar struct{ sdkDiplomacyOpening }

func (s sdkDiplomacyWar) activeTeam() (int, error) {
	if err := s.check(); err != nil {
		return 0, err
	}
	var out C.int32_t
	var f C.x5_failure
	err := s.result(C.x5_diplo_war_active_team_v1(s.p.Handle, s.p.Base, &out, &f), &f)
	return int(out), err
}
