// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

const currentSequenceUnset = -math.MaxFloat32

type currentSequenceTime struct {
	live                                                          bool
	phase                                                         uint32
	weight                                                        float32
	offset, previous, unwrapped, mapped, easeStart, easeEnd, held float32
}

type currentSequencePublication struct {
	weight, ease, at float32
	publish, detach  bool
}

func (s *currentSequenceTime) construct() {
	if s.live {
		return
	}
	*s = currentSequenceTime{live: true, weight: 1,
		offset: currentSequenceUnset, previous: currentSequenceUnset,
		unwrapped: currentSequenceUnset, mapped: currentSequenceUnset,
		easeStart: currentSequenceUnset, easeEnd: currentSequenceUnset, held: currentSequenceUnset}
}

func (s *currentSequenceTime) activate(resetTime bool, weight, duration float32, transition bool) bool {
	s.construct()
	if s.phase != 0 {
		return false
	}
	s.weight = weight
	s.phase = 1
	if duration > 0 {
		s.phase = 2
		if transition {
			s.phase = 5
		}
		s.easeStart, s.easeEnd = currentSequenceUnset, duration
	}
	if resetTime {
		s.offset = currentSequenceUnset
	}
	return true
}

func (s *currentSequenceTime) stop(sequence *KFSequence, duration float32, transition bool) (bool, error) {
	if s.phase == 0 {
		return false, nil
	}
	if duration > 0 {
		s.phase = 3
		if transition {
			s.phase = 4
		}
		s.easeStart, s.easeEnd = currentSequenceUnset, duration
		return false, nil
	}
	if s.previous != currentSequenceUnset {
		if sequence.Frequency == 0 {
			return false, unsupportedCurrent("sequence Stop divides by zero frequency")
		}
		offset := float32(pc24.Add(pc24.Sub(pc24.Div(float64(s.unwrapped), float64(sequence.Frequency)), float64(s.previous)), float64(s.offset)))
		if !finite32(offset) {
			return false, unsupportedCurrent("sequence Stop offset is nonfinite")
		}
		s.offset = offset
	}
	s.phase = 0
	s.held = currentSequenceUnset
	return true, nil
}

func (s *currentSequenceTime) mapInput(sequence *KFSequence, input float32, commit bool) (float32, error) {
	delta, base := float64(input), float64(0)
	if s.previous != currentSequenceUnset {
		delta = pc24.Sub(float64(input), float64(s.previous))
		base = float64(s.unwrapped)
	}
	unwrapped := float32(pc24.Add(pc24.Mul(delta, float64(sequence.Frequency)), base))
	mapped := float64(unwrapped)
	if sequence.Cycle == 0 {
		duration := float32(pc24.Sub(float64(sequence.Stop), float64(sequence.Start)))
		if duration == 0 {
			mapped = float64(sequence.Start)
		} else {
			if unwrapped != sequence.Stop {
				mapped = pc24.Add(math.Mod(pc24.Sub(mapped, float64(sequence.Start)), float64(duration)), float64(sequence.Start))
			}
			if mapped < float64(sequence.Start) {
				mapped = pc24.Add(mapped, float64(duration))
			}
		}
	}
	if mapped > float64(sequence.Stop) {
		mapped = float64(sequence.Stop)
	} else if mapped < float64(sequence.Start) {
		mapped = float64(sequence.Start)
	}
	if !finite32(unwrapped) || !finite32(float32(mapped)) {
		return 0, errors.New("nonfinite managed CURRENT sequence time")
	}
	if commit {
		s.previous, s.unwrapped, s.mapped = input, unwrapped, float32(mapped)
	}
	return float32(mapped), nil
}

func (s *currentSequenceTime) update(sequence *KFSequence, now float32, mapInputs bool) (currentSequencePublication, error) {
	return s.updateWithLinks(sequence, now, mapInputs, nil, nil)
}

func (s *currentSequenceTime) updateWithLinks(sequence *KFSequence, now float32, mapInputs bool, synchronize func() error, linkedInput func() (float32, error)) (currentSequencePublication, error) {
	var out currentSequencePublication
	if !finite32(now) {
		return out, errors.New("invalid managed CURRENT caller time")
	}
	if s.phase == 0 {
		return out, nil
	}
	if s.phase > 6 {
		return out, unsupportedCurrent("sequence phase %d requires linked synchronization", s.phase)
	}
	if s.offset == currentSequenceUnset {
		s.offset = math.Float32frombits(math.Float32bits(now) ^ 0x80000000)
	}
	if s.easeStart == currentSequenceUnset {
		s.easeStart = now
		s.easeEnd = float32(pc24.Add(float64(now), float64(s.easeEnd)))
	}
	if s.phase == 6 {
		if synchronize == nil {
			return out, unsupportedCurrent("CURRENT phase6 lacks its linked sequence owner")
		}
		if err := synchronize(); err != nil {
			return out, err
		}
		s.phase = 4
	}
	transitionWeight, easeWeight := float32(1), float32(1)
	switch s.phase {
	case 2, 3, 4, 5:
		if now >= s.easeEnd {
			if s.phase == 3 || s.phase == 4 {
				var err error
				out.detach, err = s.stop(sequence, 0, s.phase == 4)
				return out, err
			}
			if s.phase == 5 && s.held != currentSequenceUnset {
				s.offset = float32(pc24.Sub(float64(s.held), float64(now)))
				s.held = currentSequenceUnset
			}
			s.phase = 1
		} else {
			var numerator float64
			if s.phase == 2 || s.phase == 5 {
				numerator = pc24.Sub(float64(now), float64(s.easeStart))
			} else {
				numerator = pc24.Sub(float64(s.easeEnd), float64(now))
			}
			denominator := pc24.Sub(float64(s.easeEnd), float64(s.easeStart))
			factor := float32(pc24.Div(numerator, denominator))
			if !finite32(factor) {
				return out, unsupportedCurrent("sequence ease factor is nonfinite")
			}
			if s.phase == 2 || s.phase == 3 {
				easeWeight = factor
			} else {
				transitionWeight = factor
			}
		}
	}
	if mapInputs {
		input := s.held
		if input == currentSequenceUnset {
			if linkedInput != nil {
				var err error
				input, err = linkedInput()
				if err != nil {
					return out, err
				}
			} else {
				input = float32(pc24.Add(float64(now), float64(s.offset)))
			}
		}
		at, err := s.mapInput(sequence, input, true)
		if err != nil {
			return out, err
		}
		out = currentSequencePublication{publish: true, at: at, ease: easeWeight,
			weight: float32(pc24.Mul(float64(transitionWeight), float64(s.weight)))}
	}
	return out, nil
}

func (s *currentSequenceTime) advance(sequence *KFSequence, seconds float64) (float32, error) {
	caller := float32(seconds)
	if seconds < 0 || !finite32(caller) {
		return 0, errors.New("invalid managed CURRENT caller time")
	}
	if !s.live {
		s.activate(true, 1, 0, false)
	}
	publication, err := s.update(sequence, caller, true)
	if err != nil {
		return 0, err
	}
	if !publication.publish {
		return s.mapped, nil
	}
	return publication.at, nil
}
