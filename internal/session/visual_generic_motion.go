// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/formation"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type visualGenericMotionCalls interface {
	visualGenericCalls
	battleMapQueries
	resolveGeneric(missionUnit) error
	unitPlot(missionUnit) (uintptr, error)
	direction(missionUnit, uintptr, uintptr) (int32, error)
	layout(missionUnit, int32, int32) error
	animationSpeed(missionUnit) (float32, error)
	singleFigures() (bool, error)
	subAlive(missionUnit) (int32, error)
	activeCount(missionUnit) (int, error)
	parentTimeZero(missionUnit) error
	pathCategory(int32) (int32, error)
	categoryBase(int32) (int32, error)
}

type visualGenericMotionSub interface {
	visualGenericSub
	exchangeAngle() (float32, error)
	predictedYaw() (float32, error)
	predictedPoint() ([3]float32, error)
	movement(formation.Figure, formation.Figure, float32, bool, *float32) error
	queueDuration() (float32, error)
	defaultEvent(int32) error
	sequence(int32) (bool, error)
	dead() error
	cameraCommand() error
}

func genericMotionSub(sub visualGenericSub) (visualGenericMotionSub, error) {
	actual, ok := sub.(visualGenericMotionSub)
	if !ok {
		return nil, errors.New("generic mission lacks its physical motion Sub receiver")
	}
	return actual, nil
}

func (m *visualGenericMission) initializeMotion(c visualGenericMotionCalls) error {
	switch m.definition.Mission {
	case 12:
		return m.initializeNuke(c)
	case 16, 17, 40:
		return m.initializeExchange(c)
	default:
		return &nap.UnsupportedCurrent{Operation: "unsupported generic mission animation"}
	}
}

func (m *visualGenericMission) initializeExchange(c visualGenericMotionCalls) error {
	origin, err := c.unitPlot(m.units[0])
	if err != nil {
		return err
	}
	facing, err := c.direction(m.units[0], origin, m.plot)
	if err != nil {
		return err
	}
	event, err := c.missionEvent(37)
	if err != nil {
		return err
	}
	if err := c.layout(m.units[0], event, facing); err != nil {
		return err
	}
	if err := c.combatFlag(m.units[0], true); err != nil {
		return err
	}
	if err := m.eachSub(m.units[0], true, func(value visualGenericSub) error {
		sub, err := genericMotionSub(value)
		if err != nil {
			return err
		}
		return m.initializeAttacker(c, sub)
	}); err != nil {
		return err
	}
	if m.definition.Mission != 40 && m.units[1].sdk == 0 {
		return nil
	}
	mission := int32(37)
	if m.definition.Mission == 40 {
		mission = 40
	}
	event, err = layoutDefender(c, m.units[0], m.units[1], mission)
	if err != nil {
		return err
	}
	if m.definition.Mission == 40 {
		return m.initializeSurrenderDefender(c, event)
	}
	return impactReaction(c, m.units[1], m.definition.Mission == 16, m.definition.Seconds, .5, .3)
}

func layoutDefender(c visualGenericMotionCalls, attacker, defender missionUnit, mission int32) (int32, error) {
	if err := c.resolveGeneric(defender); err != nil {
		return 0, err
	}
	attackerPlot, err := c.unitPlot(attacker)
	if err != nil {
		return 0, err
	}
	defenderPlot, err := c.unitPlot(defender)
	if err != nil {
		return 0, err
	}
	facing, err := c.direction(defender, defenderPlot, attackerPlot)
	if err != nil {
		return 0, err
	}
	event, err := c.missionEvent(mission)
	if err != nil {
		return 0, err
	}
	if err := c.layout(defender, event, facing); err != nil {
		return 0, err
	}
	if err := c.combatFlag(defender, true); err != nil {
		return 0, err
	}
	return event, nil
}

func (m *visualGenericMission) initializeAttacker(c visualGenericMotionCalls, sub visualGenericMotionSub) error {
	if err := sub.combatFlag(true); err != nil {
		return err
	}
	angle, err := sub.exchangeAngle()
	if err != nil {
		return err
	}
	var sign float32
	if angle < 0 {
		sign = -1
	} else if angle > 0 {
		sign = 1
	}
	halfPi := math.Float32frombits(0x3fc90fdb)
	offset := float32(pc24.Mul(float64(sign), float64(-halfPi)))
	yaw, err := sub.predictedYaw()
	if err != nil {
		return err
	}
	point, err := sub.predictedPoint()
	if err != nil {
		return err
	}
	forward := formation.SourceForward(yaw)
	target := point
	if m.definition.Mission != 16 {
		size, err := c.plotSize()
		if err != nil {
			return err
		}
		target = genericExchangeTarget(point, forward, size)
	}
	missionPoint, err := c.plotPoint(m.plot)
	if err != nil {
		return err
	}
	delta, err := battleWrapDelta(c, battleDifference(missionPoint, target))
	if err != nil {
		return err
	}
	targetYaw := pc24.Atan2Add2(delta[1], delta[0], halfPi, offset)
	size, err := c.plotSize()
	if err != nil {
		return err
	}
	speed, err := c.animationSpeed(m.units[0])
	if err != nil {
		return err
	}
	speed = float32(pc24.Mul(float64(speed), float64(size)))
	if err := sub.movement(formation.Figure{Point: point, Yaw: yaw}, formation.Figure{Point: target, Yaw: targetYaw}, speed, true, nil); err != nil {
		return err
	}
	if m.definition.Mission == 40 {
		if err := sub.path(24); err != nil {
			return err
		}
		return sub.delay(2)
	}
	event, err := c.missionEvent(int32(m.definition.Mission))
	if err != nil {
		return err
	}
	path, err := c.eventPath(event)
	if err != nil {
		return err
	}
	if err := sub.path(path); err != nil {
		return err
	}
	duration, err := sub.queueDuration()
	if err != nil {
		return err
	}
	return sub.delay(float32(pc24.Sub(float64(m.definition.Seconds), float64(duration))))
}

func genericExchangeTarget(point, forward [3]float32, size float32) [3]float32 {
	third := float64(math.Float32frombits(0x3eaaaaab))
	z := pc24.Mul(pc24.Mul(float64(forward[2]), float64(size)), third)
	y := pc24.Mul(float64(float32(pc24.Mul(float64(forward[1]), float64(size)))), third)
	x := float32(pc24.Mul(float64(float32(pc24.Mul(float64(forward[0]), float64(size)))), third))
	return [3]float32{
		float32(pc24.Add(float64(x), float64(point[0]))),
		float32(pc24.Add(float64(point[1]), y)),
		float32(pc24.Add(float64(point[2]), z)),
	}
}

func (m *visualGenericMission) initializeSurrenderDefender(c visualGenericMotionCalls, event int32) error {
	return m.eachSub(m.units[1], true, func(value visualGenericSub) error {
		sub, err := genericMotionSub(value)
		if err != nil {
			return err
		}
		if err := sub.combatFlag(true); err != nil {
			return err
		}
		path, err := c.eventPath(event)
		if err != nil {
			return err
		}
		category, err := c.pathCategory(path)
		if err != nil {
			return err
		}
		base, err := c.categoryBase(category)
		if err != nil {
			return err
		}
		present, err := sub.sequence(base + 1000)
		if err != nil {
			return err
		}
		if present {
			if err := sub.path(path); err != nil {
				return err
			}
		} else {
			if err := sub.mode(2); err != nil {
				return err
			}
			if err := sub.path(0); err != nil {
				return err
			}
		}
		return sub.defaultEvent(-1)
	})
}

func impactReaction(c visualGenericMotionCalls, unit missionUnit, applyDamage bool, seconds, phase, lead float32) error {
	var desired int32
	var remaining int
	if applyDamage {
		single, err := c.singleFigures()
		if err != nil {
			return err
		}
		desired, err = c.subAlive(unit)
		if err != nil {
			return err
		}
		if single {
			if desired != 0 {
				desired = 1
			}
		}
		remaining, err = c.activeCount(unit)
		if err != nil {
			return err
		}
	}
	return eachMissionSub(c, unit, true, func(value visualGenericSub) error {
		sub, err := genericMotionSub(value)
		if err != nil {
			return err
		}
		if err := sub.combatFlag(true); err != nil {
			return err
		}
		if err := sub.defaultEvent(-1); err != nil {
			return err
		}
		impact := pc24.Mul(float64(seconds), float64(phase))
		duration, err := sub.queueDuration()
		if err != nil {
			return err
		}
		delay := float32(pc24.Sub(pc24.Sub(impact, float64(duration)), float64(lead)))
		if err := sub.path(25); err != nil {
			return err
		}
		if err := sub.delay(delay); err != nil {
			return err
		}
		path := int32(6)
		if applyDamage && int(desired) < remaining {
			if err := sub.dead(); err != nil {
				return err
			}
			remaining--
			path = 7
		}
		return sub.path(path)
	})
}

func (m *visualGenericMission) initializeNuke(c visualGenericMotionCalls) error {
	if m.units[1].sdk != 0 {
		m.flags |= 4
	}
	if err := c.combatFlag(m.units[0], true); err != nil {
		return err
	}
	if err := c.parentTimeZero(m.units[0]); err != nil {
		return err
	}
	return m.eachSub(m.units[0], true, func(value visualGenericSub) error {
		sub, err := genericMotionSub(value)
		if err != nil {
			return err
		}
		if err := sub.combatFlag(true); err != nil {
			return err
		}
		start, err := c.plotPoint(m.plot)
		if err != nil {
			return err
		}
		start[2] = float32(pc24.Add(float64(start[2]), 1000))
		target, err := c.plotPoint(m.plot)
		if err != nil {
			return err
		}
		if m.flags&4 != 0 {
			target[2] = float32(pc24.Add(float64(target[2]), 200))
		}
		duration := float32(pc24.Mul(float64(m.definition.Seconds), float64(math.Float32frombits(0x3e19999a))))
		if err := sub.movement(formation.Figure{Point: start}, formation.Figure{Point: target}, 1, false, &duration); err != nil {
			return err
		}
		if m.flags&4 != 0 {
			if err := sub.path(15); err != nil {
				return err
			}
		} else {
			if err := sub.path(4); err != nil {
				return err
			}
			if err := sub.cameraCommand(); err != nil {
				return err
			}
		}
		return sub.defaultEvent(-1)
	})
}
