//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "game_start.h"
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"errors"
)

type GameState struct {
	Turn, StartTurn, StartYear, MaxTurns, EstimateEndTurn, Handicap int
	MapSeed, SyncSeed                                               uint32
	AliveCivilizations, Plots                                       int
	Finalized                                                       bool
	Dirty                                                           []int32
}

func InitializeGame(p gamecore.Provider) (r GameState, err error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return r, e
	}
	if !h.gameConfigured || h.mapScript == nil || h.gameStarted {
		return r, errors.New("SDK game initialization requires new settings and a live selection of the map")
	}
	var state C.x5_game_state
	var d C.x5_failure
	if C.x5_game_init_v1(p.Handle, p.Base, &state, &d) == 0 {
		err = errors.New(C.GoString(&d.text[0]))
		h.fail(err)
		return r, err
	}
	if e = Check(p); e != nil {
		return r, e
	}
	h.gameStarted = true
	return GameState{Turn: int(state.turn), StartTurn: int(state.start_turn), StartYear: int(state.year), MaxTurns: int(state.max_turns),
		EstimateEndTurn: int(state.end_turn), Handicap: int(state.handicap), MapSeed: uint32(state.map_seed), SyncSeed: uint32(state.sync_seed),
		AliveCivilizations: int(state.alive), Plots: int(state.plots), Finalized: state.finalized != 0, Dirty: h.dirtyBits()}, nil
}
