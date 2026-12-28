// SPDX-License-Identifier: MIT
package nap

import "fmt"

func (a *currentActorManager) retainUnboundSequenceBinding(sequence *currentActorSequence, track *trackBinding) {
	for _, binding := range sequence.bindings {
		source := binding.source
		if source == nil {
			source = binding.track
		}
		if source == track {
			return
		}
	}
	a.retainSequenceBinding(sequence, currentSequenceBinding{controller: -1, target: -1, track: track, source: track, slot: currentBlendNoSlot, unbound: true})
}

func (a *currentActorManager) bindMissingSequenceCandidate(sequence *currentActorSequence, track *trackBinding) error {
	if track.sourceController < -1 {
		return fmt.Errorf("managed CURRENT %s has invalid candidate reference %d", track.controllerKind, track.sourceController)
	}
	if track.sourceController >= 0 {
		return unsupportedCurrent("managed %s requires its serialized KF controller candidate", track.controllerKind)
	}
	a.retainUnboundSequenceBinding(sequence, track)
	return nil
}
