// SPDX-License-Identifier: MIT
package nap

import "bonasusx5/internal/pc24"

func (a *CurrentActor) updateSequenceClock(s *currentActorSequence, now float32, mapping bool) (currentSequencePublication, error) {
	if s.link == nil {
		return s.time.update(s.timingDefinition(), now, mapping)
	}
	synchronize := func() error {
		input := float32(pc24.Add(float64(now), float64(s.time.offset)))
		target := s.link
		mapped, err := currentSequenceMorphTime(target.timingDefinition(), target.textKeys(), s.timingDefinition(), s.textKeys(), &s.time, input)
		if err != nil {
			return err
		}
		target.time.offset = float32(pc24.Sub(pc24.Div(mapped, float64(target.timingDefinition().Frequency)), float64(now)))
		return nil
	}
	linkedInput := func() (float32, error) {
		target := s.link
		wide := pc24.Add(float64(now), float64(target.time.offset))
		if float64(target.time.previous) != wide {
			if err := a.publishSequence(target, now, false); err != nil {
				return 0, err
			}
		}

		input := float32(pc24.Add(float64(now), float64(target.time.offset)))
		mapped, err := currentSequenceMorphTime(s.timingDefinition(), s.textKeys(), target.timingDefinition(), target.textKeys(), &target.time, input)
		if err != nil {
			return 0, err
		}
		return float32(pc24.Div(mapped, float64(s.timingDefinition().Frequency))), nil
	}
	return s.time.updateWithLinks(s.timingDefinition(), now, mapping, synchronize, linkedInput)
}

type CurrentSequenceOperationKind uint32

const (
	CurrentSequenceAttachOperation CurrentSequenceOperationKind = iota + 1
	CurrentSequenceDetachOperation
	CurrentSequencePublishOperation
)

type CurrentSequenceOperation struct {
	Kind               CurrentSequenceOperationKind
	Sequence           uint16
	Priority           int8
	Weight, Ease, Time float32
}

func (a *CurrentActor) SetSequenceOperationObserver(receive func(CurrentSequenceOperation)) {
	a.sequenceOperationObserver = receive
}
func (a *CurrentActor) observeSequenceOperation(operation CurrentSequenceOperation) {
	if a.sequenceOperationObserver != nil {
		a.sequenceOperationObserver(operation)
	}
}
