//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/formation"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/terrain"
)

func (r visualBattleReceiver) reachState(a *visualBattleActor, state int32) error {
	if _, err := r.figureQuery(a.figure); err != nil {
		return err
	}
	return reachVisualBattleState(a, state, r)
}
func (r visualBattleReceiver) queueActorMovement(a *visualBattleActor, phase int) error {
	point, err := r.predictedPoint(a.figure)
	if err != nil {
		return err
	}
	yaw, err := r.predictedYaw(a.figure)
	if err != nil {
		return err
	}

	speed := float32(pc24.Mul(float64(a.speeds[0]), 1.5))
	relief, ok := r.host.landscape.(*terrain.Relief)
	if !ok || relief == nil {
		return errors.New("battle: movement has no map")
	}
	period, err := relief.CurrentMovementPeriod()
	if err != nil {
		return err
	}
	movement, err := formation.NewSourceMovement(formation.Figure{Point: point, Yaw: yaw}, formation.Figure{Point: a.points[phase], Yaw: a.headings[phase]}, speed, period, true, 0)
	if err != nil {
		return err
	}
	q, err := r.figureQuery(a.figure)
	if err != nil {
		return err
	}
	return q.sub.enqueue(unitSubCommand{kind: unitMovement, duration: movement.SourceDuration(), movement: movement})
}
func (r visualBattleReceiver) queueActorPath(a *visualBattleActor, path int32) error {
	q, err := r.figureQuery(a.figure)
	if err != nil {
		return err
	}
	return q.sub.enqueue(unitSubCommand{kind: unitAnimationPath, path: path})
}
func (r visualBattleReceiver) retreatActor(a *visualBattleActor) error {
	q, err := r.figureQuery(a.figure)
	if err != nil {
		return err
	}

	return q.sub.vm.Retreat(q.sub.services(unitSubCall{queries: q}))
}
func (r visualBattleReceiver) actorDamage(a *visualBattleActor, value float32) error {
	unit := a.figure.mission.units[a.figure.side()]
	if err := r.damageOverride(unit, value); err != nil {
		return err
	}
	return r.notify(unit, 44)
}
func (r visualBattleReceiver) killActor(a *visualBattleActor) error {
	q, err := r.figureQuery(a.figure)
	if err != nil {
		return err
	}
	q.sub.fields.Flags |= 0x200
	return nil
}
