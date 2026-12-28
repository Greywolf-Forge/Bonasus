// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

type visualBattleTimingCalls interface {
	cardinalBattle(*visualBattleMission) (bool, error)
	deathCategory(*visualBattleFigure, int32, bool) (int32, error)
	rangedDeath(*visualBattleFigure) (float32, error)
	timeScale() (float32, error)
	random() (float32, error)
	canFight(*visualBattleFigure) (bool, error)
}

func (s *visualBattleChoreography) sourceDuration(reset bool) float32 {
	if reset {
		s.duration = -1
	}
	if s.duration < 0 {
		s.duration = 0
		longest := float32(0)
		for _, a := range s.actors {
			value := float32(a.period(0, 1))
			if longest < value {
				longest = value
			}
		}
		s.duration = float32(pc24.Add(float64(longest), float64(s.duration)))
		longest = 0
		for _, a := range s.actors {
			value := float32(a.period(2, 2))
			if longest < value {
				longest = value
			}
		}
		s.duration = float32(pc24.Add(float64(longest), float64(s.duration)))
	}
	return s.duration
}
func (s *visualBattleChoreography) criticalTime(reset bool) (float64, error) {
	if reset {
		s.critical = -1
	}
	if s.critical >= 0 {
		return float64(s.critical), nil
	}
	s.critical = 0
	for _, dependency := range s.dependencies {
		if dependency == nil {
			return 0, errors.New("battle: timing dependency is null")
		}
		value, err := dependency.criticalTime(reset)
		if err != nil {
			return 0, err
		}
		spill := float32(value)
		if s.critical < spill {
			s.critical = spill
		}
	}
	value := pc24.Add(float64(s.sourceDuration(reset)), float64(s.critical))
	s.critical = float32(value)
	return value, nil
}
func battleLongestStep(steps []*visualBattleChoreography) (*visualBattleChoreography, error) {
	if len(steps) == 0 {
		return nil, errors.New("battle: animation sequence is empty")
	}
	longest := steps[0]
	for _, step := range steps {
		value, err := step.criticalTime(true)
		if err != nil {
			return nil, err
		}
		spill := float32(value)
		current, err := longest.criticalTime(false)
		if err != nil {
			return nil, err
		}
		if current < float64(spill) {
			longest = step
		}
	}
	return longest, nil
}
func battleTimingLogPass(steps []*visualBattleChoreography) error {

	for _, step := range steps {
		if _, err := step.criticalTime(false); err != nil {
			return err
		}
		step.sourceDuration(false)
	}
	return nil
}
func battleCriticalPath(step *visualBattleChoreography) ([]*visualBattleChoreography, error) {
	var path []*visualBattleChoreography
	for {
		action, err := step.lastAction()
		if err != nil {
			return path, err
		}
		if battleCombatAction(action) {
			path = append(path, step)
		}
		if len(step.dependencies) == 0 {
			return path, nil
		}
		next := step.dependencies[0]
		if next == nil {
			return path, errors.New("battle: first timing dependency is null")
		}
		for _, candidate := range step.dependencies[1:] {
			if candidate == nil {
				return path, errors.New("battle: dependent step is null")
			}
			value, err := candidate.criticalTime(false)
			if err != nil {
				return path, err
			}
			spill := float32(value)
			selected, err := next.criticalTime(false)
			if err != nil {
				return path, err
			}
			if selected < float64(spill) {
				next = candidate
			}
		}
		step = next
	}
}

func finishVisualBattleChoreography(m *visualBattleMission, c visualBattleTimingCalls) error {
	cardinal, err := c.cardinalBattle(m)
	if err != nil {
		return err
	}
	steps := make([]*visualBattleChoreography, 0, len(m.steps))
	var killing []*visualBattleChoreography
	for _, entry := range m.steps {
		step, ok := entry.(*visualBattleChoreography)
		if !ok || step == nil {
			return errors.New("battle: expected an animation step for timing")
		}
		steps = append(steps, step)
		action, err := step.lastAction()
		if err != nil {
			return err
		}
		if action >= 0 && action < 4 {
			killing = append(killing, step)
		}
	}
	for _, step := range killing {
		var preceding *visualBattleFigure
		for index, actor := range step.actors {
			action, err := step.lastAction()
			if err != nil {
				return err
			}
			dies := action >= 0 && action < 2 && actor.figure.flags&1 != 0 || action >= 2 && action < 4 && actor.figure.flags&1 == 0
			if dies {
				survivor := preceding
				if survivor == nil {
					if index+1 >= len(step.actors) {
						return errors.New("battle: death animation has no following partner")
					}
					survivor = step.actors[index+1].figure
				}
				apply := true
				if battleMeleeAction(action) {
					resolved, err := c.deathCategory(survivor, 5, true)
					if err != nil {
						return err
					}

					category, err := c.deathCategory(survivor, 11, false)
					if err != nil {
						return err
					}
					apply = resolved == category
				}
				if apply {
					before := actor.delays[1]
					value, err := c.rangedDeath(survivor)
					if err != nil {
						return err
					}
					wide := float64(value)
					if !cardinal {
						wide = pc24.Mul(wide, float64(math.Float32frombits(0x3fb851ec)))
					}
					actor.delays[1] = float32(pc24.Add(wide, float64(before)))
				}
			}
			preceding = actor.figure
		}
	}
	longest, err := battleLongestStep(steps)
	if err != nil {
		return err
	}
	if err = battleTimingLogPass(steps); err != nil {
		return err
	}

	_ = m.definition.Seconds
	if _, err = longest.criticalTime(true); err != nil {
		return err
	}
	value, err := longest.criticalTime(false)
	if err != nil {
		return err
	}
	critical := float32(value)
	scale, err := c.timeScale()
	if err != nil {
		return err
	}
	wide := pc24.Sub(pc24.Mul(float64(m.definition.Seconds), float64(scale)), float64(critical))
	slack := float32(wide)
	if wide > 0 {
		path, err := battleCriticalPath(longest)
		if err != nil {
			return err
		}
		if slack > .75 && slack > math.Float32frombits(0x3f866666) {
			for len(path) > 0 && slack > math.Float32frombits(0x3f866666) {
				draw, err := c.random()
				if err != nil {
					return err
				}
				index := battleRoundInteger(pc24.ExpSelectionWeight(draw, uint32(len(path)-1)))
				if index < 0 || int(index) >= len(path) {
					return errors.New("battle: exponential draw outside the critical path")
				}
				step := path[index]
				last, err := step.lastAction()
				if err != nil {
					return err
				}
				action := int32(5)
				if battleMeleeAction(last) {
					action = 4
				}
				if index%2 != 0 {
					action += 2
				}
				if err = prependBattleAction(step, action, c.canFight); err != nil {
					return err
				}
				slack = float32(pc24.Sub(float64(slack), .75))
			}
		}
		for len(path) > 0 && slack > 0 {
			draw, err := c.random()
			if err != nil {
				return err
			}
			index := battleRoundInteger(pc24.Mul(float64(len(path)-1), float64(draw)))
			if index < 0 || int(index) >= len(path) {
				return errors.New("battle: delay draw outside the critical path")
			}
			delay := math.Float32frombits(0x3e4ccccd)
			if slack <= delay {
				delay = slack
			}
			for _, actor := range path[index].actors {
				actor.delays[0] = float32(pc24.Add(float64(delay), float64(actor.delays[0])))
			}
			slack = float32(pc24.Sub(float64(slack), float64(delay)))
		}
	}

	longest, err = battleLongestStep(steps)
	if err != nil {
		return err
	}
	if err = battleTimingLogPass(steps); err != nil {
		return err
	}
	_ = m.definition.Seconds
	_, err = longest.criticalTime(false)
	return err
}

func battleMissionLogPass(m *visualBattleMission) error {
	for _, entry := range m.steps {
		step, ok := entry.(*visualBattleChoreography)
		if !ok || step == nil {
			return errors.New("battle: expected an animation step for scheduling")
		}
		if _, err := step.criticalTime(false); err != nil {
			return err
		}
		step.sourceDuration(false)
	}
	return nil
}
