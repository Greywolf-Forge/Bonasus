//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "movement.h"
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"errors"
	"math"
)

type UnitPosition struct {
	Present         bool
	X, Y, MovesLeft int
}
type MoveResult struct {
	Effects       []TriggeredEffect `json:",omitempty"`
	Unit          UnitRef
	Before, After UnitPosition
	Messages      int
}
type GroupPath struct {
	Unit      UnitRef
	Reachable bool
	Turns     int
}

func selectionHead(p gamecore.Provider) (UnitRef, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return UnitRef{}, e
	}
	if len(h.selected) == 0 {
		return UnitRef{}, errors.New("no selected unit")
	}
	id := h.selected[0]
	return UnitRef{int(id.owner), int(id.id)}, nil
}
func selectedCommand(p gamecore.Provider, op C.int, ref UnitRef, x, y, modifiers int) (r C.x5_move_observation, e error) {
	if x < 0 || y < 0 || x > math.MaxInt32 || y > math.MaxInt32 {
		return r, errors.New("invalid plot coordinates")
	}
	var f C.x5_failure
	if C.x5_selection_move_v1(p.Handle, p.Base, op, C.int32_t(ref.Owner), C.int32_t(ref.ID), C.int32_t(x), C.int32_t(y), C.int(modifiers), &r, &f) == 0 {
		return r, errors.Join(errors.New(C.GoString(&f.text[0])), Check(p))
	}
	return r, Check(p)
}

func SelectedPath(p gamecore.Provider, x, y int) (GroupPath, error) {
	ref, e := selectionHead(p)
	if e != nil {
		return GroupPath{}, e
	}
	v, e := selectedCommand(p, C.X5_MOVE_PATH, ref, x, y, 0)
	r := GroupPath{Unit: ref, Reachable: v.found != 0}
	if r.Reachable {
		r.Turns = int(v.turns)
	}
	return r, e
}
func position(v C.x5_move_observation) UnitPosition {
	return UnitPosition{v.present != 0, int(v.x), int(v.y), int(v.remaining)}
}

func MoveSelection(p gamecore.Provider, x, y int, alt, shift, ctrl bool) (MoveResult, error) {
	var r MoveResult
	if err := issueSelectionMove(p, x, y, alt, shift, ctrl, &r); err != nil {
		return r, err
	}
	h := activeClient.Load().host
	if h.triggerCapture != nil {
		return r, errors.New("nested move effect capture")
	}
	h.triggerCapture = &r.Effects
	defer func() { h.triggerCapture = nil }()
	var err error
	r.Messages, err = DrainMessages(p)
	if err == nil {
		err = r.observePosition(p)
	}
	return r, err
}

func (r *MoveResult) observePosition(p gamecore.Provider) error {
	v, err := selectedCommand(p, C.X5_MOVE_READ, r.Unit, 0, 0, 0)
	r.After = position(v)
	return err
}

func issueSelectionMove(p gamecore.Provider, x, y int, alt, shift, ctrl bool, r *MoveResult) error {
	ref, e := selectionHead(p)
	if e != nil {
		return e
	}
	flags := 0
	if alt {
		flags |= 1
	}
	if shift {
		flags |= 2
	}
	if ctrl {
		flags |= 4
	}
	v, err := selectedCommand(p, C.X5_MOVE_ORDER, ref, x, y, flags)
	r.Unit, r.Before = ref, position(v)
	return err
}

func submitSelectionMove(p gamecore.Provider, x, y int, alt, shift, ctrl bool) (*MoveResult, error) {
	h := activeClient.Load().host
	if h.transport.move != nil || h.triggerCapture != nil {
		return nil, errors.New("nested move observation")
	}
	r := new(MoveResult)
	h.transport.move = r
	defer func() { h.transport.move = nil }()
	if err := issueSelectionMove(p, x, y, alt, shift, ctrl, r); err != nil {
		return nil, err
	}

	return r, r.observePosition(p)
}

type LocatedUnit struct {
	Unit     UnitRef
	Position UnitPosition
}

func SelectedPositions(p gamecore.Provider) ([]LocatedUnit, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return nil, err
	}
	positions := make([]LocatedUnit, 0, len(h.selected))
	for _, s := range h.selected {
		ref := UnitRef{int(s.owner), int(s.id)}
		record, e := selectedCommand(p, C.X5_MOVE_READ, ref, 0, 0, 0)
		if e != nil {
			return nil, e
		}
		positions = append(positions, LocatedUnit{ref, position(record)})
	}
	return positions, nil
}
