// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/pc24"
	"errors"
	"fmt"
	"math"
)

func (a *CurrentActor) expandActorChain(target uint16, edge KFMTransition) (uint16, KFMTransition, error) {
	if a.sequence(target) == nil {
		return target, edge, fmt.Errorf("%w %d", ErrAbsentAction, target)
	}
	a.chainIDs = nil
	a.chainWaits = nil
	for _, record := range edge.Records {
		a.chainIDs = append(a.chainIDs, uint16(record[0]))
		a.chainWaits = append(a.chainWaits, math.Float32frombits(record[1]))
	}
	a.chainIDs = append(a.chainIDs, target)
	a.chainWaits = append(a.chainWaits, -1)
	target = a.chainIDs[0]
	next, found, err := a.sourceEdge(a.current, target)
	a.chainAt = currentSequenceUnset
	a.chainActive = true
	if err != nil {
		return target, next, err
	}
	if !found {

		a.transitionStart = a.actorNow
		a.transitionMarker = ""
		return target, next, unsupportedCurrent("CURRENT chain lacks inner edge %d -> %d", a.current, target)
	}
	return target, next, nil
}

func (a *CurrentActor) chainTarget() (uint16, bool, error) {
	if !a.chainActive {
		return a.desired, false, nil
	}
	if a.chainAt != currentSequenceUnset {
		if !(a.actorNow > a.chainAt) {
			return 0, true, nil
		}
		if len(a.chainIDs) == 0 {
			return 0, false, errors.New("CURRENT chain deadline lacks its target")
		}
		a.chainAt = currentSequenceUnset
		return a.chainIDs[0], false, nil
	}
	if len(a.chainIDs) == 0 {
		return 0, false, errors.New("CURRENT chain lacks its reached ID")
	}
	reached := a.chainIDs[0]
	a.chainIDs = a.chainIDs[1:]
	if len(a.chainWaits) == 0 {
		return 0, false, errors.New("CURRENT chain lacks its paired wait")
	}
	wait := a.chainWaits[0]
	a.chainWaits = a.chainWaits[1:]
	if len(a.chainIDs) == 0 {
		a.chainAt = currentSequenceUnset
		a.chainActive = false
		return reached, false, nil
	}

	if !finite32(wait) {
		return 0, false, unsupportedCurrent("CURRENT chain wait is nonfinite")
	}
	delay := float64(wait)
	if wait == -1 {
		s := a.sequence(reached)
		if s == nil {
			return 0, false, fmt.Errorf("%w %d", ErrAbsentAction, reached)
		}
		due, _, err := s.nextTextDue("end", a.actorNow)
		if err != nil {
			return 0, false, err
		}
		lead := math.Float32frombits(0x3d086595)
		delay = pc24.Sub(pc24.Sub(float64(due), float64(a.actorNow)), float64(lead))
		if delay < 0 {
			delay = 0
		}
	}
	a.chainAt = float32(pc24.Add(delay, float64(a.actorNow)))
	return 0, true, nil
}
