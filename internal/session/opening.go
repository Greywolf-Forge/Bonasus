//go:build bts319 && linux && amd64 && cgo

package session

/*
#include <stdlib.h>
#include "opening.h"
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"errors"
	"unsafe"
)

type TeamRelations struct {
	Team       int
	Met, AtWar []int
}

func InitializeDiplomacy(p gamecore.Provider) (rows []TeamRelations, err error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return nil, e
	}
	m := h.mapScript
	if m == nil || !m.elementsReady || m.diplomacyReady {
		return nil, errors.New("diplomacy requires the completed map helper")
	}
	var relations C.x5_relations
	var f C.x5_failure
	if C.x5_init_diplomacy_v1(p.Handle, p.Base, &relations, &f) == 0 {
		err = errors.New(C.GoString(&f.text[0]))
		h.fail(err)
		return nil, err
	}
	defer C.free(unsafe.Pointer(relations.edges))
	if e = Check(p); e != nil {
		return nil, e
	}
	n := int(relations.teams)
	edges := unsafe.Slice((*byte)(unsafe.Pointer(relations.edges)), n*n)
	rows = make([]TeamRelations, n)
	for i := range rows {
		rows[i].Team = i
		for j, bits := range edges[i*n : (i+1)*n] {
			if bits&1 != 0 {
				rows[i].Met = append(rows[i].Met, j)
			}
			if bits&2 != 0 {
				rows[i].AtWar = append(rows[i].AtWar, j)
			}
		}
	}
	m.diplomacyReady = true
	return rows, nil
}

type InitialPlayer struct{ Slot, X, Y, Cities int }
type InitialUnit struct {
	Slot, ID, X, Y int
	Type           string
}
type InitialItems struct {
	Players []InitialPlayer
	Units   []InitialUnit
}

func InitializeItems(p gamecore.Provider) (InitialItems, error) {
	return initializeItems(p, false, nil)
}

func ApplyScenarioItems(p gamecore.Provider, authored bool, apply func() error) (InitialItems, error) {
	if apply == nil {
		return InitialItems{}, errors.New("missing scenario initial item callback")
	}
	return initializeItems(p, authored, apply)
}

func initializeItems(p gamecore.Provider, freeUnits bool, apply func() error) (r InitialItems, err error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return r, e
	}
	m := h.mapScript
	if m == nil || !m.diplomacyReady || m.startsReady {
		return r, errors.New("initial items require diplomacy on a fresh map")
	}
	var view C.x5_starts
	var f C.x5_failure
	if apply != nil {
		if e = apply(); e != nil {
			h.fail(e)
			return r, e
		}
	}
	if C.x5_init_items_v1(p.Handle, p.Base, truth(freeUnits), &view, &f) == 0 {
		err = errors.New(C.GoString(&f.text[0]))
		h.fail(err)
		return r, err
	}
	defer C.x5_starts_free_v1(view.owner)
	if e = Check(p); e != nil {
		return r, e
	}
	for _, v := range unsafe.Slice(view.players, int(view.count_players)) {
		r.Players = append(r.Players, InitialPlayer{int(v.slot), int(v.x), int(v.y), int(v.cities)})
	}
	for _, v := range unsafe.Slice(view.units, int(view.count_units)) {
		r.Units = append(r.Units, InitialUnit{int(v.slot), int(v.id), int(v.x), int(v.y), C.GoString(v._type)})
	}
	m.startsReady = true
	return r, nil
}

type FinalWorld struct {
	Turn, ScorePopulation, ScoreLand, ScoreTech, ScoreWonders int
	EventTriggers, ActiveTriggers                             int
	FinalInitialized                                          bool
}

func FinalizeWorld(p gamecore.Provider) (r FinalWorld, err error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return r, e
	}
	m := h.mapScript
	if m == nil || !m.startsReady || m.readyForEntry() {
		return r, errors.New("world finalization requires a fresh map with initial items")
	}
	var v C.x5_final_world
	var f C.x5_failure
	for _, phase := range []C.int32_t{C.X5_SCORE, C.X5_EVENTS, C.X5_FINALIZE} {
		if C.x5_finish_world_v1(p.Handle, p.Base, phase, &v, &f) == 0 {
			err = errors.New(C.GoString(&f.text[0]))
			h.fail(err)
			return r, err
		}
		if e = Check(p); e != nil {
			return r, e
		}
	}
	if v.finalized == 0 {
		err = errors.New("GameCore did not enter its finalized world state")
		h.fail(err)
		return r, err
	}
	m.awaitingStartEvent = v.finalized == C.X5_FINAL_PENDING_EVENT
	m.finalized = v.finalized == 1
	return FinalWorld{int(v.turn), int(v.population), int(v.land), int(v.tech), int(v.wonders), int(v.events), int(v.active_events), m.finalized}, nil
}

func (m *selectedMap) readyForEntry() bool {
	return m.finalized || m.awaitingStartEvent
}

func (m *selectedMap) confirmGameStart(p gamecore.Provider) error {
	if !m.awaitingStartEvent {
		return nil
	}
	var v C.x5_final_world
	var f C.x5_failure
	if C.x5_finish_world_v1(p.Handle, p.Base, C.X5_VERIFY_FINAL, &v, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	if err := Check(p); err != nil {
		return err
	}
	if v.finalized != 1 {
		return errors.New("GameCore did not finalize the world in GameStart")
	}
	m.awaitingStartEvent = false
	m.finalized = true
	return nil
}
