//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import "errors"

func (r visualBattleReceiver) finishChoreography(m *visualBattleMission) error {

	if len(m.steps) == 0 && len(m.figures) == 0 && !r.host.render.live {
		if err := Check(r.provider); err != nil {
			return err
		}
		for _, unit := range m.units {
			binding, err := r.host.missionBinding(unit)
			if err != nil {
				return err
			}
			owner, err := binding.unitSubOwner()
			if err != nil {
				return err
			}
			if owner.generation != 0 || binding.UnitBody != nil {
				return errors.New("empty Battle choreography after graphical Setup")
			}
		}
		return nil
	}
	return finishVisualBattleChoreography(m, r)
}
func (r visualBattleReceiver) cardinalBattle(m *visualBattleMission) (bool, error) {
	defender, err := r.query(m.units[1])
	if err != nil {
		return false, err
	}
	from, err := defender.currentPlot()
	if err != nil {
		return false, err
	}
	attacker, err := r.query(m.units[0])
	if err != nil {
		return false, err
	}
	to, err := attacker.currentPlot()
	if err != nil {
		return false, err
	}
	direction, err := battlePlotDirection(to, from)
	if err != nil {
		return false, err
	}
	return defender.cardinalDirection(direction)
}
func (r visualBattleReceiver) deathCategory(f *visualBattleFigure, path int32, resolve bool) (int32, error) {
	q, err := r.figureQuery(f)
	if err != nil {
		return 0, err
	}

	if q.sub.vm == nil {
		return -1, nil
	}
	entries, err := q.PathEntries(path)
	if err != nil {
		return 0, err
	}
	if len(entries) == 0 {
		return 0, errors.New("battle: animation path has no categories")
	}
	category := entries[0].Code
	if !resolve {
		return category, nil
	}
	return q.sub.vm.ResolveCategory(category, q.sub.services(unitSubCall{queries: q}))
}
func (r visualBattleReceiver) rangedDeath(f *visualBattleFigure) (float32, error) {
	q, err := r.figureQuery(f)
	if err != nil {
		return 0, err
	}
	return q.rangedDeathTime()
}
func (r visualBattleReceiver) timeScale() (float32, error) {

	return r.host.unitPresentationTimeScale(r.provider)
}
