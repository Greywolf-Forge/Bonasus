//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/formation"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/terrain"
)

func (h *services) currentUnitFormation(q unitSubQueries, event int32, active []*unitSubRuntime) (*formation.Template, string, error) {
	name, err := q.formationType()
	if err != nil {
		return nil, "", err
	}
	if err := h.ensureFormations(q.provider); err != nil {
		return nil, "", err
	}
	row, err := h.entities.formations.Select(name, int(event), len(active), formation.Generator{
		RandomFloat: q.RandomFloat, PlotSize: q.plotSize,
	})
	return row, name, err
}

type unitFormationTargets struct {
	place           formation.Placement
	before, targets []formation.Figure
	order           []int
}

func (h *services) currentUnitFormationTargets(q unitSubQueries, row *formation.Template, active []*unitSubRuntime, facing int32, position, chained bool) (unitFormationTargets, error) {
	var out unitFormationTargets
	place, err := h.unitFormationPlacement(q, facing, len(active))
	if err != nil {
		return out, err
	}
	if len(active) == 0 {
		if row == nil || len(row.Entries) != 0 {
			return out, errors.New("empty Unit vector has no matching formation")
		}
		return unitFormationTargets{place: place}, nil
	}
	var before []formation.Figure
	if position {
		before, err = currentPredictions(active)
		if err != nil {
			return out, err
		}
	}
	draws := make([]formation.Draw, len(active))
	for index := range draws {
		for word := range draws[index] {
			draws[index][word], err = q.RandomFloat()
			if err != nil {
				return out, err
			}
		}
	}
	if !position {
		before, err = currentPredictions(active)
		if err != nil {
			return out, err
		}
	}
	groups := make([]int, len(active))
	for index, sub := range active {
		groups[index] = sub.meshGroup
	}
	order := make([]int, len(active))
	targets, err := formation.Layout(row, place, groups, draws, before, !position && !chained, order)
	if err != nil {
		return out, err
	}
	out.place, out.before, out.targets, out.order = place, before, targets, order
	return out, nil
}

func (h *services) beginCurrentUnitCombat(q unitSubQueries, event int32) error {
	opponent, err := q.combatOpponent()
	if err != nil {
		return err
	}
	opponent, err = opponent.currentPlot()
	if err != nil {
		return err
	}
	origin, err := q.currentPlot()
	if err != nil {
		return err
	}
	direction, err := origin.estimateDirection(opponent)
	if err != nil {
		return err
	}

	active, err := h.activeCurrentSubs(q)
	if err != nil {
		return err
	}
	row, _, err := h.currentUnitFormation(q, event, active)
	if err != nil {
		return err
	}
	plot, err := q.currentPlot()
	if err != nil {
		return err
	}
	plan, err := h.currentUnitFormationTargets(plot, row, active, direction, false, false)
	if err != nil {
		return err
	}
	if len(active) == 0 {

		return nil
	}
	for _, index := range plan.order {
		sub, target := active[index], plan.targets[index]
		before, err := sub.predicted()
		if err != nil {
			return err
		}
		child := h.unitFrameQueries(q.provider, q.binding, sub)
		size, err := child.plotSize()
		if err != nil {
			return err
		}
		speed, err := child.animationSpeed()
		if err != nil {
			return err
		}
		actualSpeed := float32(pc24.Mul(float64(speed), float64(size)))
		previous := sub.joinableMovement()
		if previous == nil {
			relief, ok := h.landscape.(*terrain.Relief)
			if !ok || relief == nil {
				return errors.New("BEGIN_COMBAT movement lacks the actual map domain")
			}
			period, err := relief.CurrentMovementPeriod()
			if err != nil {
				return err
			}
			movement, err := formation.NewSourceMovement(before, target, actualSpeed, period, true, 0)
			if err != nil {
				return err
			}
			if err = sub.enqueue(unitSubCommand{kind: unitMovement, duration: movement.SourceDuration(), movement: movement}); err != nil {
				return err
			}
		} else {

			previous.movement.SourceTargetYaw(target.Yaw)
			if err = previous.movement.RebuildSource(); err != nil {
				return err
			}
			previous.duration = previous.movement.SourceDuration()
			previous.movement.SourceTargetPoint(target.Point)
			if err = previous.movement.RebuildSource(); err != nil {
				return err
			}
			previous.duration = previous.movement.SourceDuration()
		}

		if err = h.executeCurrentUnit(q, math.Float32frombits(0x3e99999a), true); err != nil {
			return err
		}
		if err = sub.enqueue(unitSubCommand{kind: unitAnimationPath, path: 3}); err != nil {
			return err
		}
		sub.notify(-1)
	}
	h.entities.visualRevision++
	return q.body.runtime.capture(h, q.body)
}

func (h *services) orderCurrentUnitSubs(q unitSubQueries) error {
	if err := q.check(); err != nil {
		return err
	}
	runtime, err := q.binding.unitSubOwner()
	if err != nil {
		return err
	}
	parked, err := orderUnitSubVector(runtime.subs, func(sub *unitSubRuntime) (bool, error) {
		if sub.owner != runtime {
			return false, errors.New("unit: combat figure belongs to a different unit")
		}
		return sub.fields.Flags&0x200 != 0, nil
	})
	if err != nil {

		if parked != nil {
			present := false
			for _, sub := range runtime.subs {
				if sub == parked {
					present = true
					break
				}
			}
			if !present {
				runtime.pending = parked
			}
		}
		return err
	}
	if len(runtime.subs) == 0 {
		return nil
	}

	members := append([]formation.Figure(nil), q.body.Members...)
	warmups := append([]float32(nil), q.body.Warmups...)
	for index, sub := range runtime.subs {
		if sub == nil || index >= len(q.body.Members) || index >= len(q.body.Warmups) {
			return errors.New("unit: combat figure or member is missing")
		}
		old := sub.ordinal
		if old < 0 || old >= len(members) || old >= len(warmups) {
			return errors.New("unit: member lost during combat reindexing")
		}
		sub.ordinal = index
		q.body.Members[index] = members[old]
		q.body.Warmups[index] = warmups[old]
	}
	return nil
}

func (h *services) endCurrentUnitCombat(q unitSubQueries) error {
	if err := h.orderCurrentUnitSubs(q); err != nil {
		return err
	}
	mission, err := h.currentUnitMission(q)
	if err != nil {
		return err
	}
	event, err := q.missionEvent(mission)
	if err != nil {
		return err
	}
	runtime, err := q.binding.unitSubOwner()
	if err != nil {
		return err
	}
	for _, sub := range runtime.subs {
		sub.notify(event)
	}
	first, err := h.visualMissions.first(missionUnit{sdk: q.binding.sdk, serial: q.binding.Serial})
	if err != nil {
		return err
	}
	battle, ok := first.(*visualBattleMission)
	if !ok {
		return errors.New("END_COMBAT reached no actual first BattleDefinition")
	}
	defender := battle.units[1]
	if battle.definition.AdvanceSquare {
		other, err := (visualBattleReceiver{h, q.provider}).query(defender)
		if err != nil {
			return err
		}
		dead, err := other.isDead()
		if err != nil {
			return err
		}
		if dead {
			return nil
		}
	}
	facing, err := q.facing()
	if err != nil {
		return err
	}
	plot, err := q.currentPlot()
	if err != nil {
		return err
	}
	return h.layoutCurrentUnit(plot, event, facing, false, false)
}
