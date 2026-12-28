// SPDX-License-Identifier: MIT
package session

import (
	"math"

	"bonasusx5/internal/pc24"
)

type visualBattleCalls interface {
	ranged(missionUnit) (bool, error)
	combatFlag(missionUnit, bool) error
	notify(missionUnit, int32) error
	damageOverride(missionUnit, float32) error
	resolve(missionUnit) error
	sub(missionUnit, int) (visualBattleSub, bool, error)
	buildRounds(*visualBattleMission) error
}
type visualBattleSub interface {
	inactive() (bool, error)
	actAsRanged() (bool, error)
	combatExempt() (bool, error)
	exchangeAngle() (float32, error)
	combatFlag(bool) error
}
type visualBattleStep interface {
	update(float32) error
	destroy()
}

type visualBattleFigure struct {
	flags    uint32
	time     float32
	angle    float32
	sub      visualBattleSub
	paired   *visualBattleFigure
	word14   uint32
	reserved *visualBattleFigure
	mission  *visualBattleMission
}

func newVisualBattleFigure(mission *visualBattleMission, sub visualBattleSub, attacker bool) (*visualBattleFigure, error) {
	value := &visualBattleFigure{time: -1, sub: sub, mission: mission}
	if attacker {
		value.flags = 1
	}
	ranged, err := sub.actAsRanged()
	if err != nil {
		return value, err
	}
	if ranged {
		value.flags |= 8
	}
	exempt, err := sub.combatExempt()
	if err != nil {
		return value, err
	}
	if !exempt {
		value.flags |= 0x10
	}
	angle, err := sub.exchangeAngle()
	if err != nil {
		return value, err
	}

	value.angle = float32(pc24.Mul(float64(angle), math.Float64frombits(0x3f91df46a2529d39)))
	if err = sub.combatFlag(true); err != nil {
		return value, err
	}
	return value, nil
}

type visualBattleMission struct {
	visualMissionEffects
	definition MissionDefinition
	units      [2]missionUnit
	plot       uintptr
	calls      visualBattleCalls
	mode       uint32
	elapsed    float32
	killed     [2]int32
	waves      int32
	roundBuild *visualBattleRoundBuild
	pending    *visualBattleFigure
	figures    []*visualBattleFigure
	steps      []visualBattleStep
}

func newVisualBattleMission(definition MissionDefinition, units [2]missionUnit, plot uintptr, calls visualBattleCalls) (*visualBattleMission, error) {
	m := &visualBattleMission{definition: definition.Clone(), units: units, plot: plot, calls: calls}

	attack, err := calls.ranged(units[0])
	if err != nil {
		return m, err
	}
	defend, err := calls.ranged(units[1])
	if err != nil {
		return m, err
	}
	if attack {
		m.mode = 1
		if !defend {
			m.mode = 3
		}
	} else if defend {
		m.mode = 2
	}
	return m, nil
}
func (m *visualBattleMission) initialize() error {

	for _, unit := range m.units {
		if err := m.calls.combatFlag(unit, true); err != nil {
			return err
		}
	}
	for _, unit := range m.units {
		if err := m.calls.notify(unit, 37); err != nil {
			return err
		}
	}
	return m.choreograph()
}
func (m *visualBattleMission) choreograph() error {

	if err := m.calls.resolve(m.units[1]); err != nil {
		return err
	}
	if err := m.calls.resolve(m.units[0]); err != nil {
		return err
	}
	for side, unit := range m.units {
		for index := 0; ; index++ {
			sub, present, err := m.calls.sub(unit, index)
			if err != nil {
				return err
			}
			if !present {
				break
			}
			inactive, err := sub.inactive()
			if err != nil {
				return err
			}
			if inactive {
				continue
			}
			figure, err := newVisualBattleFigure(m, sub, side == 0)
			m.pending = figure
			if err != nil {
				return err
			}
			m.figures = append(m.figures, figure)
			m.pending = nil
		}
	}
	return m.calls.buildRounds(m)
}
func (m *visualBattleMission) update(delta float32) error {

	for _, step := range m.steps {
		if err := step.update(delta); err != nil {
			return err
		}
	}
	m.elapsed = float32(pc24.Add(float64(delta), float64(m.elapsed)))
	return nil
}
func (m *visualBattleMission) contains(unit missionUnit) bool {
	return m.units[0] == unit || m.units[1] == unit
}
func (m *visualBattleMission) expired() bool { return m.elapsed >= m.definition.Seconds }
func (m *visualBattleMission) cleanup() error {
	for side, unit := range m.units {
		if err := m.calls.notify(unit, 38); err != nil {
			return err
		}
		if err := m.calls.combatFlag(unit, false); err != nil {
			return err
		}
		if err := m.calls.damageOverride(unit, -1); err != nil {
			return err
		}
		if err := m.calls.notify(unit, 44); err != nil {
			return err
		}
		if !m.definition.AdvanceSquare || side == 1 {
			if err := m.calls.notify(unit, -1); err != nil {
				return err
			}
		}
	}
	return nil
}
func (m *visualBattleMission) destroy() error {
	return m.visualMissionEffects.destroyEffects(func() {

		if m.roundBuild != nil {
			m.roundBuild.destroy()
			m.roundBuild = nil
		}
		m.pending = nil
		m.figures = nil
		for _, step := range m.steps {
			step.destroy()
		}
		m.steps = nil
		m.definition.Rounds = nil
		m.calls = nil
	})
}
