// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

type visualBattleChoreography struct {
	state              int32
	actions            []int32
	round              int
	actors             []*visualBattleActor
	dependencies       []*visualBattleChoreography
	critical, duration float32
	elapsed            float32
	transition         bool
	calls              visualBattleActorCalls
}

type visualBattleActor struct {
	previous                 *visualBattleActor
	state, action            int32
	actionAdvanced           bool
	figure                   *visualBattleFigure
	step                     *visualBattleChoreography
	points                   [3][3]float32
	headings, delays, speeds [3]float32
	damage                   float32
}

type visualBattleActorCalls interface {
	reachState(*visualBattleActor, int32) error
}

func newVisualBattleChoreography(calls visualBattleActorCalls) *visualBattleChoreography {
	return &visualBattleChoreography{critical: -1, duration: -1, calls: calls}
}
func newVisualBattleActor(step *visualBattleChoreography, figure *visualBattleFigure, damage float32) *visualBattleActor {
	return &visualBattleActor{figure: figure, step: step, speeds: [3]float32{150, 150, 150}, damage: damage}
}
func (s *visualBattleChoreography) destroy() {
	for _, actor := range s.actors {
		actor.previous = nil
		actor.figure = nil
		actor.step = nil
	}
	s.actors = nil
	s.dependencies = nil
	s.actions = nil
	s.calls = nil
}
func (s *visualBattleChoreography) update(delta float32) error {

	if s.state == 0 {
		for _, dependency := range s.dependencies {
			if dependency == nil {
				return errors.New("battle: step dependency is null")
			}
			if dependency.state != 2 {
				return nil
			}
		}
		s.state = 1
		s.elapsed = 0
	}
	if s.state != 1 {
		return nil
	}
	s.elapsed = float32(pc24.Add(float64(delta), float64(s.elapsed)))
	for _, actor := range s.actors {
		if actor == nil {
			return errors.New("battle: step participant is null")
		}
		if err := actor.update(s.elapsed); err != nil {
			return err
		}
	}

	for _, actor := range s.actors {
		if actor.state != 7 {
			return nil
		}
	}
	s.state = 2
	return nil
}
func (s *visualBattleChoreography) lastAction() (int32, error) {
	if len(s.actions) == 0 {
		return 0, errors.New("Battle reached an empty source action vector")
	}
	return s.actions[len(s.actions)-1], nil
}

func visualBattleActionDuration(action int32) float32 {
	switch action {
	case 0, 1, 2, 3:
		return math.Float32frombits(0x3f8ccccd)
	case 4, 5, 6, 7:
		return .75
	case 8, 9, 10:
		return math.Float32frombits(0x3dcccccd)
	case 11:
		return 2
	default:
		return 0
	}
}

func (s *visualBattleChoreography) actionTime(index int) float32 {
	count := len(s.actions)
	if index == -1 {
		index = count
	}
	if index < count {
		count = index + 1
	}
	result := float64(0)
	for i := 0; i < count; i++ {
		result = pc24.Add(result, float64(visualBattleActionDuration(s.actions[i])))
	}
	return float32(result)
}
func visualBattleXYDistance(a, b [3]float32) float64 {
	x := pc24.Sub(float64(a[0]), float64(b[0]))
	y := pc24.Sub(float64(a[1]), float64(b[1]))
	return pc24.Sqrt(pc24.Add(pc24.Mul(y, y), pc24.Mul(x, x)))
}
func (a *visualBattleActor) period(first, last int) float64 {

	sum := float64(0)
	for stage := first; stage <= last; stage++ {
		sum = pc24.Add(sum, float64(a.delays[stage]))
		if stage != 2 {
			sum = pc24.Add(sum, pc24.Div(visualBattleXYDistance(a.points[stage+1], a.points[stage]), float64(a.speeds[stage])))
		}
		if stage == 1 {
			sum = pc24.Add(float64(a.step.actionTime(-1)), float64(float32(sum)))
		}
	}
	return sum
}
func (a *visualBattleActor) setState(target int32) error {
	next := a.state + 1
	if target == 4 && a.actionAdvanced {
		next = a.state
	}
	for state := next; state <= target; state++ {
		if a.step.calls == nil {
			return errors.New("battle: animation sequence handler is missing")
		}
		if err := a.step.calls.reachState(a, state); err != nil {
			return err
		}
	}
	a.state = target
	a.actionAdvanced = false
	return nil
}
func (a *visualBattleActor) update(elapsed float32) error {

	if elapsed < 0 {
		return a.setState(0)
	}
	remain := pc24.Sub(float64(elapsed), float64(a.delays[0]))
	if remain <= 0 {
		return a.setState(1)
	}

	difference := func(from, to int) float64 {
		x := float32(pc24.Sub(float64(a.points[to][0]), float64(a.points[from][0])))
		y := float32(pc24.Sub(float64(a.points[to][1]), float64(a.points[from][1])))
		return pc24.Sqrt(pc24.Add(pc24.Mul(float64(y), float64(y)), pc24.Mul(float64(x), float64(x))))
	}
	remain = pc24.Sub(remain, pc24.Div(difference(0, 1), float64(a.speeds[0])))
	if remain <= 0 {
		return a.setState(2)
	}
	remain = pc24.Sub(remain, float64(a.delays[1]))
	spill := float32(remain)
	if remain <= 0 {
		return a.setState(3)
	}
	previous := float32(0)
	for index := range a.step.actions {
		current := a.step.actionTime(index)
		span := pc24.Sub(float64(current), float64(previous))
		spill = float32(pc24.Sub(float64(spill), span))
		previous = current
		if spill <= 0 {
			a.actionAdvanced = int32(index) > a.action
			a.action = int32(index)
			return a.setState(4)
		}
	}
	remain = pc24.Sub(float64(spill), float64(a.delays[2]))
	if remain <= 0 {
		return a.setState(5)
	}
	remain = pc24.Sub(remain, pc24.Div(difference(1, 2), float64(a.speeds[2])))
	if remain <= 0 {
		return a.setState(6)
	}
	return a.setState(7)
}
