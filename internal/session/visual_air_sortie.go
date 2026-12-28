//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/formation"
	"bonasusx5/internal/pc24"
)

type timedAirCalls interface {
	visualGenericMotionCalls
	defineFloat(string) (float32, error)
	airSetting(string) (bool, error)
	flightCourse(missionUnit, bool, bool) (formation.FlightCourse, error)
	airDeath(missionUnit, int) (bool, error)
	airSuicide(missionUnit) (bool, error)
	airborne(missionUnit) (bool, error)
	flightPeriod() ([2]float32, error)
	reactionUnit(missionUnit, uintptr) (missionUnit, error)
	unhideParent(missionUnit) error
	flightSub(missionUnit, int) (flightFigure, bool, error)
}
type flightFigure interface {
	prepareFlight() error
	predictedPoint() ([3]float32, error)
	predictedYaw() (float32, error)
	publish(*unitSubCommand) error
}

var _ timedAirCalls = visualAirReceiver{}

func (m *visualAirMission) interceptPoint(c timedAirCalls, point [3]float32) error {
	height, err := c.defineFloat("AIR_BOMB_HEIGHT")
	if err != nil {
		return err
	}
	if !unitSubFinite(height) {
		return errors.New("nonfinite air interception height")
	}
	point[2] = height
	m.target = point
	return nil
}

func flightOrigin(c timedAirCalls, u missionUnit) ([3]float32, error) {
	plot, err := c.unitPlot(u)
	if err != nil {
		return [3]float32{}, err
	}
	return c.plotPoint(plot)
}

func (m *visualAirMission) initializeSortie(c timedAirCalls) error {
	if m.units[0].sdk == 0 || m.plot == 0 || !m.definition.HasPlot || m.definition.Seconds < 0 || !unitSubFinite(m.definition.Seconds) {
		return errors.New("invalid timed air mission")
	}
	if m.definition.Mission == 14 {
		return m.initializeDrop(c)
	}
	if m.units[1].sdk != 0 {
		m.flags |= 1
		target, err := c.plotPoint(m.plot)
		if err != nil {
			return err
		}
		if err = m.interceptPoint(c, target); err != nil {
			return err
		}
		for side, u := range m.units {
			killed, err := c.airDeath(u, m.definition.AirDamage[side])
			if err != nil {
				return err
			}
			if killed {
				m.flags |= 2
				break
			}
		}
	}
	for side, u := range m.units {
		if u.sdk == 0 {
			continue
		}
		dead, err := c.airDeath(u, m.definition.AirDamage[side])
		if err != nil {
			return err
		}
		point, err := c.plotPoint(m.plot)
		if err != nil {
			return err
		}
		if side == 1 {
			if m.definition.AirDamage[side] > 0 {
				point, err = flightOrigin(c, m.units[0])
				if err != nil {
					return err
				}
			} else {
				point = m.target
			}
		}
		route, err := buildFlight(c, u, point, dead, m.definition.AirDamage[1-side] > 0)
		if err != nil {
			return err
		}
		if m.definition.AirDamage[side] > 0 {
			if err = m.interceptPoint(c, route[1]); err != nil {
				return err
			}
		}
		if err = m.launch(c, side, route); err != nil {
			return err
		}
	}

	defender, err := c.reactionUnit(m.units[0], m.plot)
	if err != nil || defender.sdk == 0 {
		return err
	}
	if m.flags&1 != 0 {
		suppress, err := c.airSetting("BystanderReaction")
		if err != nil || suppress {
			return err
		}
	}
	m.extra = defender
	if _, err = layoutDefender(c, m.units[0], defender, 37); err != nil {
		return err
	}
	return impactReaction(c, defender, true, m.definition.Seconds, .75, .5)
}

func buildFlight(c timedAirCalls, u missionUnit, target [3]float32, dead, hit bool) (formation.Sortie, error) {
	course, err := c.flightCourse(u, dead, hit)
	if err != nil {
		return formation.Sortie{}, err
	}
	return formation.NewSortie(course, target, formation.FlightInputs{
		Origin: func() ([3]float32, error) { return flightOrigin(c, u) },
		Random: c.random, Define: c.defineFloat,
	})
}

func (m *visualAirMission) initializeDrop(c timedAirCalls) error {
	if err := c.unhideParent(m.units[0]); err != nil {
		return err
	}
	single, err := c.airSetting("AirMissionSingleFigure")
	if err != nil {
		return err
	}
	for i := 0; ; i++ {
		sub, present, err := c.flightSub(m.units[0], i)
		if err != nil {
			return err
		}
		if !present {
			break
		}
		for _, cmd := range []*unitSubCommand{
			{kind: unitTemporaryHide, hidden: !single},
			{kind: unitDelay, duration: float32(pc24.Mul(float64(i), .75))},
			{kind: unitTemporaryHide},
			{kind: unitWarmup, path: 20, remaining: .1},
			{kind: unitDelay, duration: 5},
		} {
			if err = sub.publish(cmd); err != nil {
				return err
			}
		}
	}
	if m.units[1].sdk == 0 {
		return nil
	}
	m.flags |= 1
	point, err := c.plotPoint(m.plot)
	if err != nil {
		return err
	}
	route, err := buildFlight(c, m.units[1], point, false, true)
	if err != nil {
		return err
	}
	if err = m.interceptPoint(c, point); err != nil {
		return err
	}
	return m.launch(c, 1, route)
}

func (m *visualAirMission) launch(c timedAirCalls, side int, route formation.Sortie) error {
	unit := m.units[side]
	suicide, err := c.airSuicide(unit)
	if err != nil {
		return err
	}
	for i := 0; ; i++ {
		sub, present, err := c.flightSub(unit, i)
		if err != nil || !present {
			return err
		}
		if err = sub.prepareFlight(); err != nil {
			return err
		}
		at, err := sub.predictedPoint()
		if err != nil {
			return err
		}
		yaw, err := sub.predictedYaw()
		if err != nil {
			return err
		}
		flying, err := c.airborne(unit)
		if err != nil {
			return err
		}
		if flying {
			if err = m.publishFlight(c, sub, side, suicide, route); err != nil {
				return err
			}
		}

		if err = sub.publish(&unitSubCommand{kind: unitPosition, position: formation.Figure{Point: at, Yaw: yaw}}); err != nil {
			return err
		}
		if err = sub.publish(&unitSubCommand{kind: unitAnimationMode, mode: 1}); err != nil {
			return err
		}
	}
}

func (m *visualAirMission) publishFlight(c timedAirCalls, sub flightFigure, side int, suicide bool, route formation.Sortie) error {
	period, err := c.flightPeriod()
	if err != nil {
		return err
	}
	moves, err := route.Movements(period)
	if err != nil {
		return err
	}
	var legs []*unitSubCommand
	for _, move := range moves {
		legs = append(legs, &unitSubCommand{kind: unitMovement, movement: move, duration: move.SourceDuration()})
	}
	travel, err := unitCommandGroup(unitSequence, legs...)
	if err != nil {
		return err
	}
	animation, err := m.flightAnimation(c, side, suicide)
	if err != nil {
		return err
	}
	for _, track := range []*unitSubCommand{travel, animation} {
		if err = track.storeDuration(m.definition.Seconds); err != nil {
			return err
		}
	}
	group, err := unitCommandGroup(unitParallel, travel, animation)
	if err != nil {
		return err
	}
	return sub.publish(group)
}

func (m *visualAirMission) flightAnimation(c timedAirCalls, side int, suicide bool) (*unitSubCommand, error) {
	seq := []*unitSubCommand{{kind: unitAnimationMode, mode: 1}}
	var elapsed float32
	delay := func(d float32) { seq = append(seq, &unitSubCommand{kind: unitDelay, duration: d}) }
	path := func(id int32) { seq = append(seq, &unitSubCommand{kind: unitAnimationPath, path: id}) }
	if m.definition.Mission != 13 {
		if m.flags&1 != 0 {
			winner := 0
			if m.definition.AirDamage[1] < m.definition.AirDamage[0] {
				winner = 1
			}
			air, err := c.airborne(m.units[winner])
			if err != nil {
				return nil, err
			}
			attack, hit := float32(.22), float32(.26)
			if !air {
				replace, err := c.airSetting("AirMissionFigureOpacity")
				if err != nil {
					return nil, err
				}
				attack, hit = .12, .18
				if replace {
					attack, hit = 1, 1
				}
			}
			if winner == side {
				elapsed = attack
				delay(elapsed)
				clip, err := c.airSetting("AirInterceptClip")
				if err != nil {
					return nil, err
				}
				if clip {
					path(41)
				} else {
					path(20)
				}
			} else {
				elapsed = hit
				delay(elapsed)
				dead, err := c.airDeath(m.units[side], m.definition.AirDamage[side])
				if err != nil {
					return nil, err
				}
				if dead {
					path(7)
				} else {
					path(6)
				}
			}
		} else {
			elapsed = .45
			delay(elapsed)
			if suicide {
				seq = append(seq, &unitSubCommand{kind: unitAnimationMode, mode: 4})
				path(4)
				seq = append(seq, &unitSubCommand{kind: unitFlag, flag: 0x200, enable: true})
			} else {
				path(11)
			}
		}
	}
	if !suicide {
		delay(unitSubSub(.8, elapsed))
		elapsed = .8
		seq = append(seq, &unitSubCommand{kind: unitAnimationMode, mode: 2})
	}
	fixed, err := c.airSetting("AirMissionFigureHide")
	if err != nil {
		return nil, err
	}
	if fixed {
		delay(1)
	} else {
		delay(unitSubSub(1, elapsed))
	}
	return unitCommandGroup(unitSequence, seq...)
}
