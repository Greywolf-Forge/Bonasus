//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "cold.h"
*/
import "C"

import (
	"bytes"
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/save"
)

type ResumedGame struct {
	WallGroups        []save.WallGroup `json:",omitempty"`
	LocalUnits        []LocatedUnit
	Positions         []LocatedUnit
	InterfaceBytes    int
	PristineInterface bool
	Entry             TurnEntry
	Pending           []PendingPopup
}

func ResumeSavedGame(p gamecore.Provider) (r ResumedGame, err error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return r, err
	}
	if h.cold == nil || !h.cold.python || h.cold.resumed || h.mapScript == nil || h.mapScript.turnPrepared || !h.appInitialized {
		return r, errors.New("cold resume requires a freshly restored application world")
	}
	r.InterfaceBytes = len(h.cold.envelope.Interface)
	var empty [8 * 4]byte
	r.PristineInterface = bytes.Equal(h.cold.envelope.Interface, empty[:])
	lines, wall, err := save.SplitMapLines(h.cold.envelope.Interface, len(h.score.stamps))
	if err != nil {
		return r, err
	}
	archive, known, err := save.ReadWallInterface(wall)
	if err != nil {
		return r, err
	}
	if err = h.restoreSigns(p, h.cold.envelope.Interface); err != nil {
		return r, err
	}

	h.cold.skippedChecksum = h.cold.envelope.ChecksumFlag != 0

	h.lines = strategyLines{saved: lines, revision: 1}
	h.walls.archive = archive
	h.walls.opaque = !known
	r.WallGroups = archive.Groups()
	before := C.x5_resume_world{}
	var f C.x5_failure
	if C.x5_cold_ready(p.Handle, p.Base, &before, &f) == 0 {
		return r, errors.New(C.GoString(&f.text[0]))
	}
	defer C.x5_resume_drop(&before)
	for _, u := range unsafe.Slice(before.local_units, int(before.local_count)) {
		r.LocalUnits = append(r.LocalUnits, LocatedUnit{
			Unit:     UnitRef{Owner: int(before.active), ID: int(u.id)},
			Position: UnitPosition{Present: true, X: int(u.x), Y: int(u.y), MovesLeft: int(u.remaining)},
		})
	}
	if r.Entry, err = prepareTurn(p, h); err != nil {
		return r, err
	}
	if r.Entry.ActivePlayer != int(before.active) || r.Entry.ActiveTurns != int(before.active_turns) || r.Entry.Turn != int(before.turn) || r.Entry.Slice != int(before.slice) || r.Entry.Elapsed != int(before.elapsed) {
		return r, errors.New("cold preparation changed serialized game time or active seat")
	}
	r.Positions, err = SelectedPositions(p)
	if err != nil {
		return r, err
	}
	r.Pending, err = ReadPendingPopups(p)
	if err == nil {
		h.cold.resumed = true
	}
	return r, err
}
