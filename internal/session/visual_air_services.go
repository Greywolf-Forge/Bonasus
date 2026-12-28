//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"

	"bonasusx5/internal/formation"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/terrain"
)

type visualAirReceiver struct{ visualGenericReceiver }
type visualAirSubReceiver struct{ visualGenericSubReceiver }

func (r visualAirReceiver) airSub(unit missionUnit, index int) (visualAirSubReceiver, bool, error) {
	value, present, err := r.visualBattleReceiver.sub(unit, index)
	if err != nil || !present {
		return visualAirSubReceiver{}, present, err
	}
	actual, ok := value.(visualBattleSubReceiver)
	if !ok {
		return visualAirSubReceiver{}, false, errors.New("Air lost its physical Sub receiver")
	}
	return visualAirSubReceiver{visualGenericSubReceiver{actual}}, true, nil
}
func (r visualAirReceiver) defineFloat(name string) (float32, error) {
	if err := r.check(); err != nil {
		return 0, err
	}
	return detailFloat(r.provider, name)
}
func (r visualAirReceiver) selectionIndex(unit missionUnit) (int32, error) {
	q, err := r.query(unit)
	if err != nil {
		return 0, err
	}
	return q.selectionIndex(-1)
}
func (s visualAirSubReceiver) replaceDefault(candidate *unitSubDefaultCommand) error {
	q, err := s.query()
	if err != nil {
		return err
	}
	queue, err := q.sub.sourceQueue()
	if err != nil {
		return err
	}
	return queue.replaceDefault(candidate)
}
func (s visualAirSubReceiver) predictedPoint() ([3]float32, error) {
	q, err := s.query()
	if err != nil {
		return [3]float32{}, err
	}
	queue, err := q.sub.sourceQueue()
	if err != nil {
		return [3]float32{}, err
	}
	local, err := q.sub.currentLocal()
	if err != nil {
		return [3]float32{}, err
	}
	return predictUnitSubPoint(local, queue.queue), nil
}
func (s visualAirSubReceiver) predictedYaw() (float32, error) {
	q, err := s.query()
	if err != nil {
		return 0, err
	}
	queue, err := q.sub.sourceQueue()
	if err != nil {
		return 0, err
	}
	local, err := q.sub.currentLocal()
	if err != nil {
		return 0, err
	}
	return predictUnitSubYaw(local, queue.queue), nil
}

func (r visualAirReceiver) initializePatrol(m *visualAirMission) error {
	sub, present, err := r.airSub(m.units[0], 0)
	if err != nil {
		return err
	}
	if !present {
		return errors.New("Air patrol reached an empty physical Parent Sub vector")
	}
	plot, err := r.unitPlot(m.units[0])
	if err != nil {
		return err
	}
	index, err := r.selectionIndex(m.units[0])
	if err != nil {
		return err
	}
	limit, err := r.selectionLimit()
	if err != nil {
		return err
	}
	_ = float32(pc24.Div(float64(index), float64(limit)))
	if m.pendingDefault != nil {
		return errors.New("Air patrol constructor continuation reentered")
	}
	m.pendingDefault = &unitSubDefaultCommand{}
	if err := m.pendingDefault.constructPatrol(plot, r); err != nil {
		return err
	}
	patrol := m.pendingDefault
	if err := sub.replaceDefault(patrol); err != nil {
		return err
	}
	m.pendingDefault = nil

	start, err := sub.predictedPoint()
	if err != nil {
		return err
	}
	startYaw, err := sub.predictedYaw()
	if err != nil {
		return err
	}
	if patrol.released {
		return errors.New("Air initializer outlived its patrol controller")
	}
	target, err := patrol.patrol.InitialPoint()
	if err != nil {
		return err
	}
	targetYaw, err := patrol.patrol.InitialYaw(func(v [3]float32) ([3]float32, error) { return battleWrapDelta(r, v) })
	if err != nil {
		return err
	}
	if patrol.released {
		return errors.New("Air initializer retired its captured patrol controller")
	}
	bank, err := patrol.patrol.InitialBank()
	if err != nil {
		return err
	}
	speed, err := r.defineFloat("AIR_PATROL_SPEED")
	if err != nil {
		return err
	}
	q, err := sub.query()
	if err != nil {
		return err
	}
	period, err := r.flightPeriod()
	if err != nil {
		return err
	}
	m.pendingMovement = &unitSubCommand{kind: unitMovement}
	move, err := formation.NewSourceMovement(formation.Figure{Point: start, Yaw: startYaw},
		formation.Figure{Point: target, Yaw: targetYaw}, speed, period, true, bank)
	m.pendingMovement.movement = move
	m.pendingMovement.duration = move.SourceDuration()
	if err != nil {
		return err
	}
	q, err = sub.query()
	if err != nil {
		return err
	}
	if err := q.sub.enqueueOwnedCommand(m.pendingMovement); err != nil {
		return err
	}
	m.pendingMovement = nil
	return nil
}

func (r visualAirReceiver) cleanupAir(m *visualAirMission) error {
	for _, unit := range m.units {
		if unit.sdk == 0 {
			continue
		}
		parent, err := r.query(unit)
		if err != nil {
			return err
		}
		captured := parent.binding.unitRuntime
		for index := 0; ; index++ {
			sub, present, err := r.airSub(unit, index)
			if err != nil {
				return err
			}
			if !present {
				break
			}
			if sub.runtime != captured {
				return errors.New("Air cleanup replaced its captured physical Parent")
			}
			if err := sub.combatFlag(false); err != nil {
				return err
			}
			if m.definition.Mission == 7 {
				if m.pendingDefault != nil {
					return errors.New("Air cleanup constructor continuation reentered")
				}
				m.pendingDefault = &unitSubDefaultCommand{}
				if err := m.pendingDefault.constructNormal(r.missionEvent); err != nil {
					return err
				}
				if err := sub.replaceDefault(m.pendingDefault); err != nil {
					return err
				}
				m.pendingDefault = nil
			}
		}
		q, err := r.query(unit)
		if err != nil {
			return err
		}
		if q.binding != parent.binding || q.binding.unitRuntime != captured {
			return errors.New("Air cleanup resync lost its captured Parent")
		}
		q, err = q.currentPlot()
		if err != nil {
			return err
		}
		if err := r.host.placeCurrentUnitPlot(q, true, func() error {
			return r.host.placeCurrentUnitPlot(q, false, nil)
		}); err != nil {
			return fmt.Errorf("air mission %d resync unit %d (world=%t, live=%t, body=%t, generation=%d): %w",
				m.definition.Mission, unit.serial, r.host.plots.requested, r.host.render.live, q.body != nil, captured.generation, err)
		}
		if err := r.notify(unit, 42); err != nil {
			return err
		}
	}
	if m.extra.sdk == 0 {
		return nil
	}
	if err := r.combatFlag(m.extra, false); err != nil {
		return err
	}
	for index := 0; ; index++ {
		sub, present, err := r.airSub(m.extra, index)
		if err != nil {
			return err
		}
		if !present {
			break
		}
		if err := sub.combatFlag(false); err != nil {
			return err
		}
	}
	if err := r.reorder(m.extra); err != nil {
		return err
	}
	if err := r.notify(m.extra, 44); err != nil {
		return err
	}
	return r.notify(m.extra, -1)
}

var _ visualAirCalls = visualAirReceiver{}
var _ unitPatrolConstructorCalls = visualAirReceiver{}

func (r visualAirReceiver) airSetting(name string) (bool, error) {
	if err := r.check(); err != nil {
		return false, err
	}
	return r.host.engineSettings.Toggle(name)
}

func (r visualAirReceiver) airDeath(unit missionUnit, damage int) (bool, error) {
	q, err := r.query(unit)
	if err != nil {
		return false, err
	}
	maximum, err := q.maximumHitPoints()
	if err != nil {
		return false, err
	}
	if maximum <= 0 {
		return false, errors.New("Air mission has invalid hit point limit")
	}
	return damage >= int(maximum), nil
}
func (r visualAirReceiver) airborne(unit missionUnit) (bool, error) {
	q, err := r.query(unit)
	if err != nil {
		return false, err
	}
	domain, err := q.domain()
	return domain == 1, err
}
func (r visualAirReceiver) airSuicide(unit missionUnit) (bool, error) {
	q, err := r.query(unit)
	if err != nil {
		return false, err
	}
	return q.suicide()
}
func (r visualAirReceiver) flightPeriod() ([2]float32, error) {
	if err := r.check(); err != nil {
		return [2]float32{}, err
	}
	relief, ok := r.host.landscape.(*terrain.Relief)
	if !ok || relief == nil {
		return [2]float32{}, errors.New("Air movement lacks its actual map domain")
	}
	return relief.CurrentMovementPeriod()
}
func (r visualAirReceiver) flightCourse(unit missionUnit, dead, hit bool) (formation.FlightCourse, error) {
	if dead {
		return formation.EvadeFlight, nil
	}
	q, err := r.query(unit)
	if err != nil {
		return 0, err
	}
	attacking, err := q.attacking()
	if err != nil || attacking {
		return formation.ExecuteFlight, err
	}
	timer, err := q.combatTimer()
	if err != nil || timer == 0 {
		return formation.ExecuteFlight, err
	}
	attacking, err = q.attacking()
	if err != nil {
		return 0, err
	}
	if !attacking && hit {
		return formation.DefendFlight, nil
	}
	return formation.EvadeFlight, nil
}
func (r visualAirReceiver) reactionUnit(unit missionUnit, plot uintptr) (missionUnit, error) {
	q, err := r.query(unit)
	if err != nil {
		return missionUnit{}, err
	}
	q.plot = plot
	return q.bestDefender()
}
func (r visualAirReceiver) unhideParent(unit missionUnit) error {
	q, err := r.query(unit)
	if err != nil {
		return err
	}
	return q.binding.setUnitHidden(false)
}
func (r visualAirReceiver) flightSub(unit missionUnit, i int) (flightFigure, bool, error) {
	sub, ok, err := r.airSub(unit, i)
	return sub, ok, err
}
func (s visualAirSubReceiver) prepareFlight() error {
	q, err := s.query()
	if err != nil {
		return err
	}
	call := unitSubCall{queries: q}
	if err = q.sub.vm.ClearFadeLayers(q.sub.services(call)); err != nil {
		return err
	}
	q.sub.fields.Flags = q.sub.fields.Flags&^0x200 | 0x800
	return q.sub.temporaryHide(false, call)
}
func (s visualAirSubReceiver) publish(cmd *unitSubCommand) error {
	q, err := s.query()
	if err != nil {
		return err
	}
	return q.sub.enqueueOwnedCommand(cmd)
}
