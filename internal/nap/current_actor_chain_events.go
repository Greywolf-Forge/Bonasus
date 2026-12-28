// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/pc24"
	"errors"
	"math"
)

func (a *CurrentActor) transitionProjection(from, to uint16, edge KFMTransition, start, end float32) (currentTransitionProjection, error) {
	source, target := a.sequence(from), a.sequence(to)
	if source == nil || target == nil {
		return currentTransitionProjection{}, errors.New("CURRENT callback projection lost its loaded source/target")
	}
	duration := math.Float32frombits(edge.ValueBits)

	if edge.Kind <= 2 && !finite32(duration) {
		return currentTransitionProjection{}, unsupportedCurrent("CURRENT callback projection duration is nonfinite")
	}
	switch edge.Kind {
	case 0:
		return currentTransitionMarkerProjection(source, target, edge.TextPairs, duration, start, end)
	case 1:
		return currentTransitionLinkedProjection(source, target, duration, start, end)
	case 2:
		out := currentTransitionProjection{sourceTime: end, pair: -1}
		out.duration = float32(pc24.Add(pc24.Div(pc24.Sub(float64(end), float64(start)), float64(source.timingDefinition().Frequency)), float64(duration)))
		q := target.timingDefinition()
		period := float32(pc24.Sub(float64(q.Stop), float64(q.Start)))
		wide := pc24.Mul(float64(duration), float64(q.Frequency))
		product := float32(wide)
		if wide <= float64(period) {
			out.time = product
			return out, nil
		}
		if q.Cycle == 2 {
			out.time = period
			return out, nil
		}
		if period == 0 {
			return out, unsupportedCurrent("CURRENT callback projection divides by zero period")
		}
		quotient := float32(pc24.Div(float64(product), float64(period)))
		out.time = float32(pc24.Sub(float64(period), pc24.Sub(pc24.Mul(math.Ceil(float64(quotient)), float64(period)), float64(product))))

		if !finite32(out.time) {
			return out, unsupportedCurrent("CURRENT pending text projection is nonfinite")
		}
		return out, nil
	default:
		return currentTransitionProjection{}, unsupportedCurrent("CURRENT callback projection requires nested KFM kind %d", edge.Kind)
	}
}

type currentChainForecast struct {
	a                                                 *CurrentActor
	id                                                uint16
	sequence                                          *currentActorSequence
	time, end, due, deactivationDue, incomingDuration float32
	next                                              int
	endWait                                           float32
}

func currentForecastEnd(sequence *currentActorSequence, at, wait float32) float32 {
	q := sequence.timingDefinition()
	var span float64
	if wait == -1 {
		span = pc24.Sub(pc24.Sub(float64(q.Stop), float64(q.Start)), float64(at))
	} else {
		span = pc24.Mul(float64(wait), float64(q.Frequency))
	}
	return float32(pc24.Add(span, float64(at)))
}
func (a *CurrentActor) chainContains(id uint16) bool {
	for _, candidate := range a.chainIDs {
		if id == candidate {
			return true
		}
	}
	return false
}
func (a *CurrentActor) callbackForecast() (*currentChainForecast, error) {
	edge, found, err := a.sourceEdge(a.current, a.pending)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, unsupportedCurrent("CURRENT callback forecast reached missing KFM edge %d -> %d", a.current, a.pending)
	}
	sourceTime := a.transitionSourceTime
	if sourceTime == currentSequenceUnset {
		sourceTime = 0
	}
	projection, err := a.transitionProjection(a.current, a.pending, edge, sourceTime, sourceTime)
	if err != nil {
		return nil, err
	}
	f := &currentChainForecast{a: a, id: a.pending, sequence: a.sequence(a.pending), time: projection.time, due: a.transitionEnd, deactivationDue: a.transitionStart, incomingDuration: math.Float32frombits(edge.ValueBits)}
	if len(a.chainWaits) != 0 {
		f.endWait = a.chainWaits[0]
		f.end = currentForecastEnd(f.sequence, f.time, a.chainWaits[0])
		f.next = 1
	}
	return f, nil
}
func (f *currentChainForecast) advance() (bool, float32, error) {
	if f.next >= len(f.a.chainIDs) {
		return false, 0, nil
	}
	if f.next >= len(f.a.chainWaits) {
		return false, 0, unsupportedCurrent("CURRENT callback forecast reached a chain ID without its physical wait")
	}
	next := f.a.chainIDs[f.next]
	wait := f.a.chainWaits[f.next]
	edge, found, err := f.a.sourceEdge(f.id, next)
	if err != nil {
		return false, 0, err
	}
	if !found {
		return false, 0, unsupportedCurrent("CURRENT callback forecast reached missing KFM edge %d -> %d", f.id, next)
	}

	if !finite32(f.endWait) {
		return false, 0, unsupportedCurrent("CURRENT callback forecast wait is nonfinite")
	}
	projection, err := f.a.transitionProjection(f.id, next, edge, f.time, f.end)
	if err != nil {
		return false, 0, err
	}

	f.deactivationDue = float32(pc24.Add(pc24.Add(pc24.Sub(float64(projection.sourceTime), float64(f.time)), float64(f.incomingDuration)), float64(f.deactivationDue)))
	deactivation := f.deactivationDue
	f.due = float32(pc24.Add(float64(f.due), float64(projection.duration)))
	f.id, f.sequence, f.time = next, f.a.sequence(next), projection.time
	f.endWait = wait
	f.end = currentForecastEnd(f.sequence, f.time, wait)
	f.incomingDuration = math.Float32frombits(edge.ValueBits)
	f.next++
	return true, deactivation, nil
}
func (a *CurrentActor) activationDue(id uint16) (float32, error) {
	if a.hasAdditionalSequence(id) {
		return currentSequenceUnset, nil
	}
	if id == a.current {
		return currentSequenceUnset, nil
	}
	if id == a.pending {
		return a.transitionEnd, nil
	}
	if a.pending == CurrentNoSequence || !a.chainContains(id) {
		return currentSequenceUnset, nil
	}
	f, err := a.callbackForecast()
	if err != nil {
		return 0, err
	}
	for f.id != id {
		ok, _, err := f.advance()
		if err != nil {
			return 0, err
		}
		if !ok {
			return currentSequenceUnset, nil
		}
	}
	return f.due, nil
}
func (a *CurrentActor) deactivationDue(id uint16) (float32, error) {
	if a.hasAdditionalSequence(id) {
		return currentSequenceUnset, nil
	}
	if id == a.current {
		if a.pending != CurrentNoSequence && a.actorNow <= a.transitionStart {
			return a.transitionStart, nil
		}
		return currentSequenceUnset, nil
	}
	if a.pending == CurrentNoSequence || !a.chainContains(id) {
		return currentSequenceUnset, nil
	}
	f, err := a.callbackForecast()
	if err != nil {
		return 0, err
	}
	for {
		previous := f.id
		ok, due, err := f.advance()
		if err != nil {
			return 0, err
		}
		if !ok {
			return currentSequenceUnset, nil
		}
		if previous == id {
			return due, nil
		}
	}
}
func (a *CurrentActor) forecastTextDue(registration *currentEventRegistration, id uint16) (float32, int, error) {
	if a.pending == CurrentNoSequence || id != a.pending && !a.chainContains(id) {
		return currentSequenceUnset, -1, nil
	}
	f, err := a.callbackForecast()
	if err != nil {
		return 0, -1, err
	}
	for f.id != id {
		ok, _, err := f.advance()
		if err != nil {
			return 0, -1, err
		}
		if !ok {
			return currentSequenceUnset, -1, nil
		}
	}
	at, key := f.sequence.firstText(registration.Text)
	if key >= 0 {
		registration.matchedSequence, registration.matchedKey = id, key
	}
	if at == currentSequenceUnset {
		return currentSequenceUnset, -1, nil
	}

	if f.next < len(a.chainIDs) {

		if !finite32(f.endWait) {
			return 0, -1, unsupportedCurrent("CURRENT callback forecast wait is nonfinite")
		}
		if at > f.end {
			return currentSequenceUnset, -1, nil
		}
	}
	wide := pc24.Sub(float64(at), float64(f.time))
	delta := float32(wide)
	if wide < 0 {
		q := f.sequence.timingDefinition()
		delta = float32(pc24.Add(pc24.Sub(float64(q.Stop), float64(q.Start)), float64(delta)))
	}
	due := float32(pc24.Add(pc24.Div(float64(delta), float64(f.sequence.timingDefinition().Frequency)), float64(f.due)))
	return due, key, nil
}
