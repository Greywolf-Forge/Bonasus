// SPDX-License-Identifier: MIT
package session

import "bonasusx5/internal/pc24"

type visualGenericCalls interface {
	sub(missionUnit, int) (visualGenericSub, bool, error)
	combatFlag(missionUnit, bool) error
	notify(missionUnit, int32) error
	reorder(missionUnit) error
	random() (float32, error)
	missionEvent(int32) (int32, error)
	eventPath(int32) (int32, error)
	eventEffect(int32) (int32, error)
	plotPoint(uintptr) ([3]float32, error)
	effect(int32, [3]float32) error
	sound([3]float32) error
	initializeMotion(*visualGenericMission) error
}

type visualGenericSub interface {
	inactive() (bool, error)
	combatFlag(bool) error
	delay(float32) error
	path(int32) error
	mode(int32) error
}

type visualGenericMission struct {
	visualMissionEffects
	definition MissionDefinition
	units      [2]missionUnit
	plot       uintptr
	calls      visualGenericCalls
	elapsed    float32
	flags      uint32
}

func newVisualGenericMission(definition MissionDefinition, units [2]missionUnit, plot uintptr, calls visualGenericCalls) *visualGenericMission {
	return &visualGenericMission{definition: definition.Clone(), units: units, plot: plot, calls: calls}
}

func (m *visualGenericMission) eachSub(unit missionUnit, activeOnly bool, visit func(visualGenericSub) error) error {
	return eachMissionSub(m.calls, unit, activeOnly, visit)
}

func eachMissionSub(c visualGenericCalls, unit missionUnit, activeOnly bool, visit func(visualGenericSub) error) error {
	for index := 0; ; index++ {
		sub, present, err := c.sub(unit, index)
		if err != nil || !present {
			return err
		}
		if activeOnly {
			inactive, err := sub.inactive()
			if err != nil {
				return err
			}
			if inactive {
				continue
			}
		}
		if err := visit(sub); err != nil {
			return err
		}
	}
}

func (m *visualGenericMission) initialize() error {
	m.flags = 0
	switch m.definition.Mission {
	case 32, 36:
		return nil
	case 18:
		return m.eachSub(m.units[0], true, func(sub visualGenericSub) error {
			delay, err := m.calls.random()
			if err != nil {
				return err
			}
			if err := sub.delay(delay); err != nil {
				return err
			}
			if err := sub.combatFlag(true); err != nil {
				return err
			}
			event, err := m.calls.missionEvent(18)
			if err != nil {
				return err
			}
			path, err := m.calls.eventPath(event)
			if err != nil {
				return err
			}
			if err := sub.path(path); err != nil {
				return err
			}
			return sub.delay(m.definition.Seconds)
		})
	case 41:
		return m.eachSub(m.units[0], true, func(sub visualGenericSub) error {
			if err := sub.mode(0); err != nil {
				return err
			}
			event, err := m.calls.missionEvent(41)
			if err != nil {
				return err
			}
			path, err := m.calls.eventPath(event)
			if err != nil {
				return err
			}
			if err := sub.path(path); err != nil {
				return err
			}
			return sub.delay(1)
		})
	default:
		return m.calls.initializeMotion(m)
	}
}

func (m *visualGenericMission) update(delta float32) error {

	m.elapsed = float32(pc24.Add(float64(delta), float64(m.elapsed)))
	var fraction float32
	switch m.definition.Mission {
	case 16, 17:
		fraction = 0.5
	case 18:
		fraction = 0.6
	default:
		return nil
	}
	if m.flags&1 != 0 || !(float64(m.elapsed) >= pc24.Mul(float64(m.definition.Seconds), float64(fraction))) {
		return nil
	}
	event, err := m.calls.missionEvent(int32(m.definition.Mission))
	if err != nil {
		return err
	}
	effect, err := m.calls.eventEffect(event)
	if err != nil {
		return err
	}
	if effect != -1 {
		point, err := m.calls.plotPoint(m.plot)
		if err != nil {
			return err
		}
		if err := m.calls.effect(effect, point); err != nil {
			return err
		}
		point, err = m.calls.plotPoint(m.plot)
		if err != nil {
			return err
		}
		if err := m.calls.sound(point); err != nil {
			return err
		}
	}
	m.flags |= 1
	return nil
}

func (m *visualGenericMission) contains(unit missionUnit) bool {
	return m.units[0] == unit || m.units[1] == unit
}
func (m *visualGenericMission) expired() bool { return m.elapsed >= m.definition.Seconds }

func (m *visualGenericMission) cleanup() error {

	for _, unit := range m.units {
		if unit.sdk == 0 {
			continue
		}
		if err := m.calls.combatFlag(unit, false); err != nil {
			return err
		}
		if err := m.eachSub(unit, false, func(sub visualGenericSub) error { return sub.combatFlag(false) }); err != nil {
			return err
		}
	}
	switch m.definition.Mission {
	case 16, 17:
		if err := m.calls.notify(m.units[0], -1); err != nil {
			return err
		}
		if m.units[1].sdk != 0 {
			if m.definition.Mission == 16 {
				if err := m.calls.reorder(m.units[1]); err != nil {
					return err
				}
				if err := m.calls.notify(m.units[1], 44); err != nil {
					return err
				}
			}
			return m.calls.notify(m.units[1], -1)
		}
	}
	return nil
}

func (m *visualGenericMission) destroy() error {

	return m.visualMissionEffects.destroyEffects(func() {
		m.calls = nil
		m.definition.Rounds = nil
	})
}
