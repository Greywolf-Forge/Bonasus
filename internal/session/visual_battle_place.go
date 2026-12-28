//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

func (r visualBattleReceiver) storeActorPoint(a *visualBattleActor, phase int, point [3]float32) error {
	if phase > 0 {
		q, err := r.figureQuery(a.figure)
		if err != nil {
			return err
		}
		difference, err := battleWrapDelta(q, battleDifference(point, a.points[phase-1]))
		if err != nil {
			return err
		}
		for i := range point {
			point[i] = float32(pc24.Add(float64(difference[i]), float64(a.points[phase-1][i])))
		}
	}
	a.points[phase] = point
	return nil
}
func (r visualBattleReceiver) betweenActorYaw(a, other *visualBattleActor) (float32, error) {
	if other == nil {
		return 0, errors.New("battle: opposing participant is null")
	}
	q, err := r.figureQuery(a.figure)
	if err != nil {
		return 0, err
	}
	delta, err := battleWrapDelta(q, battleDifference(other.points[0], a.points[0]))
	if err != nil {
		return 0, err
	}
	return pc24.Atan2Add(delta[1], delta[0], math.Float32frombits(0x3fc90fdb)), nil
}
func (r visualBattleReceiver) placeActor(s *visualBattleChoreography, phase int, a, previous *visualBattleActor) error {

	q, err := r.figureQuery(a.figure)
	if err != nil {
		return err
	}
	from, err := q.currentPlot()
	if err != nil {
		return err
	}
	opponent, err := q.combatOpponent()
	if err != nil {
		return err
	}
	to, err := opponent.currentPlot()
	if err != nil {
		return err
	}
	direction, err := battlePlotDirection(from, to)
	if err != nil {
		return err
	}
	action, err := s.lastAction()
	if err != nil {
		return err
	}
	var other *visualBattleActor
	if battleCombatAction(action) {
		for _, actor := range s.actors {
			if (actor.figure.flags^a.figure.flags)&1 != 0 {
				other = actor
				break
			}
		}
	}
	south, err := q.directionAngle(4)
	if err != nil {
		return err
	}
	facing, err := q.directionAngle(direction)
	if err != nil {
		return err
	}
	yaw := float32(pc24.Sub(pc24.Sub(float64(south), float64(facing)), float64(a.figure.angle)))
	switch phase {
	case 0:
		a.speeds[0] = 150
		if previous != nil {
			a.points[0] = previous.points[2]
			a.headings[0] = previous.headings[2]
			return nil
		}
		point, err := r.predictedPoint(a.figure)
		if err != nil {
			return err
		}
		a.points[0] = point
		heading, err := r.predictedYaw(a.figure)
		if err != nil {
			return err
		}
		a.headings[0] = heading
		return nil
	case 2:

		if a.points[2][0] != 0 || a.points[2][1] != 0 || a.points[2][2] != 0 {
			return nil
		}
		if err := r.storeActorPoint(a, 2, a.points[1]); err != nil {
			return err
		}
		a.headings[2] = yaw
		return nil
	case 1:
	default:
		return nil
	}
	action, err = s.lastAction()
	if err != nil {
		return err
	}
	prevAction := int32(12)
	if previous != nil {
		prevAction, err = previous.step.lastAction()
		if err != nil {
			return err
		}
	}
	otherPreviousAction := int32(12)
	if other != nil && other.previous != nil {
		otherPreviousAction, err = other.previous.step.lastAction()
		if err != nil {
			return err
		}
	}
	attacker := a.figure.flags&1 != 0
	selfRanged := a.figure.flags&8 != 0
	otherRanged := other != nil && other.figure.flags&8 != 0
	stay := func() error {
		if err := r.storeActorPoint(a, 1, a.points[0]); err != nil {
			return err
		}
		a.headings[1] = yaw
		return nil
	}
	if action == 9 || action == 10 {
		flee := (action == 9 && attacker) || (action == 10 && !attacker)
		if !flee {
			return stay()
		}
		angle := pc24.Sub(-float64(yaw), float64(math.Float32frombits(0x3fc90fdb)))
		sin, cos := pc24.CosThenSin(angle)
		size, err := q.plotSize()
		if err != nil {
			return err
		}
		wideSize := pc24.Mul(float64(size), .5)
		x := pc24.Mul(float64(cos), wideSize)
		y := float32(pc24.Mul(float64(sin), wideSize))
		z := float32(pc24.Mul(wideSize, 0))
		target := [3]float32{float32(pc24.Sub(float64(a.points[0][0]), x)), float32(pc24.Sub(float64(a.points[0][1]), float64(y))), float32(pc24.Sub(float64(a.points[0][2]), float64(z)))}
		if err := r.storeActorPoint(a, 1, target); err != nil {
			return err
		}
		a.headings[1] = -yaw
		return nil
	}
	exchange := func(fromPrevious bool) error {
		first, last, err := r.exchangeActorTargets(s, a, fromPrevious)
		if err != nil {
			return err
		}
		if err = r.storeActorPoint(a, 1, first); err != nil {
			return err
		}
		a.headings[1] = yaw
		if err = r.storeActorPoint(a, 2, last); err != nil {
			return err
		}
		a.headings[2] = yaw
		return nil
	}
	if previous == nil {
		if battleCombatAction(action) && !selfRanged && (attacker || otherRanged) {
			return exchange(false)
		}
		if !battleMeleeAction(action) && battleCombatAction(action) {
			yaw, err = r.betweenActorYaw(a, other)
			if err != nil {
				return err
			}
		}
		point, err := r.predictedPoint(a.figure)
		if err != nil {
			return err
		}
		if err = r.storeActorPoint(a, 1, point); err != nil {
			return err
		}
		a.headings[1] = yaw
		return nil
	}
	if !battleCombatAction(action) || (prevAction >= 4 && prevAction < 8) {
		return stay()
	}

	if battleMeleeAction(action) {
		if !selfRanged && (otherRanged || (battleCombatAction(otherPreviousAction) && (!battleCombatAction(prevAction) || attacker))) {
			return exchange(true)
		}
	} else {
		yaw, err = r.betweenActorYaw(a, other)
		if err != nil {
			return err
		}
	}
	return stay()
}

func (r visualBattleReceiver) exchangeActorTargets(s *visualBattleChoreography, a *visualBattleActor, fromPrevious bool) ([3]float32, [3]float32, error) {
	var other *visualBattleActor
	for _, actor := range s.actors {
		if (actor.figure.flags^a.figure.flags)&1 != 0 {
			other = actor
			break
		}
	}
	if other == nil {
		return [3]float32{}, [3]float32{}, errors.New("battle: no more opposing actors")
	}
	point := other.points[0]
	var err error
	if !fromPrevious {
		point, err = r.predictedPoint(other.figure)
		if err != nil {
			return point, point, err
		}
	}
	q, err := r.figureQuery(a.figure)
	if err != nil {
		return point, point, err
	}
	from, err := q.currentPlot()
	if err != nil {
		return point, point, err
	}
	oq, err := r.figureQuery(other.figure)
	if err != nil {
		return point, point, err
	}
	to, err := oq.currentPlot()
	if err != nil {
		return point, point, err
	}
	direction, err := battlePlotDirection(to, from)
	if err != nil {
		return point, point, err
	}
	angle, err := battleExchangeAngle(a.figure, other.figure, direction, q.directionAngle)
	if err != nil {
		return point, point, err
	}
	sin, cos := pc24.SinThenCos(angle)
	size, err := q.plotSize()
	if err != nil {
		return point, point, err
	}
	delta := [3]float32{float32(pc24.Mul(float64(sin), float64(size))), float32(pc24.Mul(float64(cos), float64(size))), float32(pc24.Mul(float64(size), 0))}
	sum, count := float32(0), float32(0)
	for _, actor := range s.actors {
		member, err := r.figureQuery(actor.figure)
		if err != nil {
			return point, point, err
		}
		distance, err := member.battleDistance()
		if err != nil {
			return point, point, err
		}
		sum = float32(pc24.Add(float64(distance), float64(sum)))
		count = float32(pc24.Add(float64(count), 1))
	}
	distance := float64(.25)
	if count > .5 {
		distance = pc24.Div(float64(sum), float64(count))
	}

	x := pc24.Mul(float64(delta[0]), distance)
	y := float32(pc24.Mul(float64(delta[1]), distance))
	z := float32(pc24.Mul(float64(delta[2]), distance))
	point[0] = float32(pc24.Add(x, float64(point[0])))
	point[1] = float32(pc24.Add(float64(point[1]), float64(y)))
	point[2] = float32(pc24.Add(float64(point[2]), float64(z)))
	last, err := s.lastAction()
	if err != nil {
		return point, point, err
	}
	if !battleMeleeAction(last) && (last >= 0 && last < 4 || last >= 9 && last <= 11) {
		for i := range point {
			sum := pc24.Add(float64(a.points[0][i]), float64(point[i]))
			if i == 2 {
				sum = float64(float32(sum))
			}
			point[i] = float32(pc24.Mul(sum, .5))
		}
	}
	end := point
	point[2] = 0
	return point, end, nil
}
