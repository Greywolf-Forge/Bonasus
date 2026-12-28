//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"time"

	"bonasusx5/internal/formation"
)

type profileUnitJournalRow struct {
	Incarnation        uint32
	WorldRevision      uint64
	Turn               int
	ObservedAtNS       int64
	BeforeProfileStart bool `json:",omitempty"`
	formation.UnitJournalObservation
}

func (p *frameProfile) recordUnitJournal(incarnation uint32, revision uint64, turn int, event formation.UnitJournalObservation) {
	if p == nil || !p.UnitJournal || !p.stop.IsZero() {
		return
	}
	row := profileUnitJournalRow{
		Incarnation: incarnation, WorldRevision: revision, Turn: turn,
		BeforeProfileStart: p.start.IsZero(), UnitJournalObservation: event,
	}
	if !row.BeforeProfileStart {
		row.ObservedAtNS = time.Since(p.start).Nanoseconds()
	}
	p.UnitJournalRows = append(p.UnitJournalRows, row)
}
