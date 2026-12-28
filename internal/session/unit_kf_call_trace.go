//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"encoding/json"
	"fmt"
	"os"

	"bonasusx5/internal/presentation"
)

var traceUnitKFCall = os.Getenv("X5_TRACE_UNIT_KF_CALL") == "1"

type unitKFCallTrace struct {
	Unit               UnitRef
	Incarnation        uint32
	Serial, Generation uint64
	MemberOrdinal      int
	FrameKnown         bool
	FrameIncarnation   uint32
	FrameOrdinal       uint64
	Call               presentation.CurrentKFCallObservation
}

func (sub *unitSubRuntime) unitKFCallObserver(q unitSubQueries) func(presentation.CurrentKFCallObservation) {
	if sub == nil || sub.owner == nil || q.host == nil || q.body == nil {
		return nil
	}
	host := q.host
	identity := unitKFCallTrace{
		Unit: q.body.Unit, Incarnation: sub.owner.incarnation,
		Serial: sub.owner.serial, Generation: sub.owner.generation, MemberOrdinal: sub.ordinal,
	}
	return func(call presentation.CurrentKFCallObservation) {
		observation := identity
		observation.Call = call

		if frame := host.unitFrame.activeFrame; frame != nil {
			observation.FrameKnown = true
			observation.FrameIncarnation, observation.FrameOrdinal = frame.Incarnation, frame.Ordinal
		}
		if line, err := json.Marshal(observation); err == nil {
			fmt.Fprintf(os.Stderr, "X5_UNIT_KF_CALL %s\n", line)
		}
	}
}
