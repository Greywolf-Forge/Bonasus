// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/pc24"
	"math"
)

func (s *currentActorSequence) rawMarkerTime(marker string) float32 {
	if marker == "" {
		return currentSequenceUnset
	}
	at, _ := s.firstText(marker)
	return at
}

func (s *currentActorSequence) closestTransitionPair(pairs [][2]string, at float32, closest *float32) (int, error) {
	if len(pairs) == 0 || pairs[0][0] == "" {
		return -1, nil
	}
	q := s.timingDefinition()
	period := float32(pc24.Sub(float64(q.Stop), float64(q.Start)))
	*closest = at
	if at > q.Stop {
		if q.Cycle == 2 {
			return -1, nil
		}
		if period == 0 {
			return -1, unsupportedCurrent("CURRENT marker projection divides by zero period")
		}
		quotient := float32(pc24.Div(float64(at), float64(period)))
		at = float32(pc24.Sub(float64(at), pc24.Mul(math.Floor(float64(quotient)), float64(period))))
	}
	best := float32(math.MaxFloat32)
	chosen := -1
	for index, pair := range pairs {
		delta := pc24.Sub(float64(s.rawMarkerTime(pair[0])), float64(at))
		if delta < 0 {
			delta = pc24.Add(delta, float64(period))
		}
		if delta < float64(best) {
			best = float32(delta)
			chosen = index
		}
	}
	*closest = float32(pc24.Add(float64(best), float64(*closest)))
	return chosen, nil
}

type currentTransitionProjection struct {
	time, duration, sourceTime float32
	pair                       int
}

func currentTransitionMarkerProjection(source, target *currentActorSequence, pairs [][2]string, duration, start, end float32) (currentTransitionProjection, error) {
	out := currentTransitionProjection{pair: -1}
	if len(pairs) == 0 || len(pairs) == 1 && pairs[0][0] == "" {
		marker := "start"
		if len(pairs) == 1 {
			marker = pairs[0][1]
		}
		out.time = target.rawMarkerTime(marker)
		delta := float32(pc24.Sub(float64(end), float64(start)))
		out.duration = float32(pc24.Add(pc24.Div(float64(delta), float64(source.timingDefinition().Frequency)), float64(duration)))
		out.sourceTime = end
		return out, nil
	}
	closest := float32(0)
	selected, err := source.closestTransitionPair(pairs, end, &closest)
	if err != nil {
		return out, err
	}
	out.pair = selected
	if selected < 0 {
		out.time = target.timingDefinition().Start
		out.sourceTime = source.timingDefinition().Stop
	} else {
		sourceMarker, targetMarker := pairs[selected][0], pairs[selected][1]
		if sourceMarker == "" {
			sourceMarker = "start"
		}
		if targetMarker == "" {
			targetMarker = "start"
		}
		out.sourceTime = source.rawMarkerTime(sourceMarker)
		out.time = target.rawMarkerTime(targetMarker)
	}
	out.duration = float32(pc24.Add(pc24.Div(pc24.Sub(float64(closest), float64(start)), float64(source.timingDefinition().Frequency)), float64(duration)))
	return out, nil
}
