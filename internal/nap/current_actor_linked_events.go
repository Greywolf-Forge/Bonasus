// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/pc24"
	"math"
)

func currentTransitionLinkedProjection(source, target *currentActorSequence, duration, start, end float32) (currentTransitionProjection, error) {
	out := currentTransitionProjection{sourceTime: end, pair: -1}
	out.duration = float32(pc24.Add(pc24.Div(pc24.Sub(float64(end), float64(start)), float64(source.timingDefinition().Frequency)), float64(duration)))
	input := float32(pc24.Div(float64(end), float64(source.timingDefinition().Frequency)))
	mapped, err := currentSequenceMorphTime(target.timingDefinition(), target.textKeys(), source.timingDefinition(), source.textKeys(), &source.time, input)
	if err != nil {
		return out, err
	}
	base := float32(mapped)
	q := target.timingDefinition()
	remaining := pc24.Sub(float64(q.Stop), float64(base))
	var span float32
	if duration == -1 {
		span = float32(pc24.Sub(pc24.Sub(float64(q.Stop), float64(q.Start)), float64(start)))
	} else {
		span = float32(pc24.Mul(float64(duration), float64(q.Frequency)))
	}
	if float64(span) > remaining {
		period := float32(pc24.Sub(float64(q.Stop), float64(q.Start)))
		quotient := pc24.Div(pc24.Sub(float64(span), remaining), float64(period))
		cycles := math.Ceil(quotient)
		adjusted := pc24.Add(pc24.Mul(cycles, float64(period)), pc24.Sub(float64(q.Stop), float64(base)))
		out.time = float32(pc24.Sub(float64(q.Stop), pc24.Sub(adjusted, float64(span))))
	} else {
		out.time = float32(pc24.Add(float64(span), float64(base)))
	}
	return out, nil
}
