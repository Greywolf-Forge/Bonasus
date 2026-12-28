// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

func (a *CurrentActor) Reset() error {
	if a != nil && a.terminal {
		return unsupportedCurrent("terminal Actor cannot execute Reset")
	}
	if a == nil {
		return errors.New("nil CURRENT actor")
	}
	if a.physicalCtorPhase == 1 || a.physicalKFM.pendingRetain {
		return unsupportedCurrent("Actor Reset precedes completion of its constructor +08 retain")
	}
	if a.currentActorManager != nil {
		for slot := 0; slot < len(a.sequences); slot++ {
			sequence := a.sequences[slot]
			if sequence == nil {
				continue
			}
			if _, err := a.stopSequence(sequence, 0, false); err != nil {
				return err
			}
		}
	}
	a.autoActivate = false
	a.current, a.desired, a.pending = CurrentNoSequence, CurrentNoSequence, CurrentNoSequence
	a.actorNow = currentSequenceUnset
	a.lastCallbackDue = math.MaxFloat32
	a.actorPhase = 0
	a.transitionStart = math.MaxFloat32
	a.transitionEnd = currentSequenceUnset
	a.transitionSourceTime = currentSequenceUnset
	a.transitionMarker = ""
	a.transitionMarkerPresent = false
	a.callbacksDirty = false
	a.deferred = false
	a.chainActive = false
	a.chainAt = currentSequenceUnset
	a.chainIDs = nil
	a.chainWaits = nil
	a.additionalSequences = nil
	return nil
}
