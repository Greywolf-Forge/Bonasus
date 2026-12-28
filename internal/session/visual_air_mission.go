//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type visualAirCalls interface {
	initializePatrol(*visualAirMission) error
	cleanupAir(*visualAirMission) error
}

type visualAirMission struct {
	visualMissionEffects
	definition MissionDefinition
	units      [2]missionUnit
	plot       uintptr
	calls      visualAirCalls
	elapsed    float32
	flags      uint32
	target     [3]float32
	extra      missionUnit

	pendingDefault  *unitSubDefaultCommand
	pendingMovement *unitSubCommand
}

func newVisualAirMission(definition MissionDefinition, units [2]missionUnit, plot uintptr, calls visualAirCalls) *visualAirMission {
	return &visualAirMission{definition: definition.Clone(), units: units, plot: plot, calls: calls}
}
func (m *visualAirMission) initialize() error {
	if m.calls == nil {
		return errors.New("Air initializer lacks its actual receivers")
	}
	if m.definition.Mission == 7 {
		return m.calls.initializePatrol(m)
	}
	switch m.definition.Mission {
	case 13, 14, 15, 39:
		c, ok := m.calls.(timedAirCalls)
		if !ok {
			return errors.New("air mission has no physical motion receiver")
		}
		return m.initializeSortie(c)
	}
	return &nap.UnsupportedCurrent{Operation: fmt.Sprintf("unsupported air mission initializer for mission %d", m.definition.Mission)}
}
func (m *visualAirMission) update(delta float32) error {
	m.elapsed = float32(pc24.Add(float64(delta), float64(m.elapsed)))
	return nil
}
func (m *visualAirMission) contains(unit missionUnit) bool {
	return m.units[0] == unit || m.units[1] == unit || m.extra == unit
}
func (m *visualAirMission) expired() bool {
	if m.definition.Mission == 7 {
		return false
	}
	return !(m.definition.Seconds > m.elapsed)
}
func (m *visualAirMission) cleanup() error {
	if m.calls == nil {
		return errors.New("Air cleanup lacks its actual receivers")
	}
	return m.calls.cleanupAir(m)
}
func (m *visualAirMission) destroy() error {
	if m.pendingDefault != nil || m.pendingMovement != nil {

		return errors.New("Air destructor retains an incomplete owning caller continuation")
	}
	return m.visualMissionEffects.destroyEffects(func() {
		m.calls = nil
		m.definition.Rounds = nil
	})
}

var _ visualMission = (*visualAirMission)(nil)
