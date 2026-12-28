//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
)

func (h *services) missionBinding(unit missionUnit) (*entityBinding, error) {
	holder := h.entities.bySDK[unit.sdk]
	binding := h.entities.byHolder[holder]
	if unit.sdk == 0 || unit.serial == 0 || binding == nil || binding.Kind != UnitEntity || binding.sdk != unit.sdk || binding.Serial != unit.serial {
		return nil, errors.New("visual mission lost its physical Unit/Entity allocation")
	}
	return binding, nil
}
func (h *services) appendVisualMission(p gamecore.Provider, definition MissionDefinition, units [2]missionUnit, plot uintptr) error {
	switch definition.Mission {
	case 37:
		if definition.Kind != GroundBattle {
			return errors.New("BEGIN_COMBAT lacks its actual BattleDefinition")
		}
		value, err := newVisualBattleMission(definition, units, plot, visualBattleReceiver{h, p})
		value.visualMissionEffects.slot = &h.ordinaryEffects
		if err != nil {
			return errors.Join(err, value.destroy())
		}
		return h.visualMissions.append(value)
	case 7, 13, 14, 15, 39:
		if definition.Kind != AirDefinition {
			return errors.New("air mission lacks its actual CvAirMissionDefinition")
		}
		value := newVisualAirMission(definition, units, plot, visualAirReceiver{visualGenericReceiver{visualBattleReceiver{h, p}}})
		value.visualMissionEffects.slot = &h.ordinaryEffects
		return h.visualMissions.append(value)
	case 12, 16, 17, 18, 32, 36, 40, 41:
		if definition.Kind != BaseDefinition {
			return errors.New("generic mission lacks its actual base definition")
		}
		value := newVisualGenericMission(definition, units, plot, visualGenericReceiver{visualBattleReceiver{h, p}})
		value.visualMissionEffects.slot = &h.ordinaryEffects
		return h.visualMissions.append(value)
	default:
		return nil
	}
}

type visualBattleReceiver struct {
	host     *services
	provider gamecore.Provider
}

func (r visualBattleReceiver) query(unit missionUnit) (unitSubQueries, error) {
	binding, err := r.host.missionBinding(unit)
	if err != nil {
		return unitSubQueries{}, err
	}
	return r.host.unitParentQueries(r.provider, binding)
}
func (r visualBattleReceiver) ranged(unit missionUnit) (bool, error) {
	q, err := r.query(unit)
	if err != nil {
		return false, err
	}
	return q.IsRanged()
}
func (r visualBattleReceiver) combatFlag(unit missionUnit, value bool) error {
	binding, err := r.host.missionBinding(unit)
	if err != nil {
		return err
	}
	if value {
		binding.unitFields.Flags |= 0x800
	} else {
		binding.unitFields.Flags &^= 0x800
	}
	return nil
}
func (r visualBattleReceiver) notify(unit missionUnit, mission int32) error {
	q, err := r.query(unit)
	if err != nil {
		return err
	}
	return r.host.notifyCurrentUnit(q, mission)
}
func (r visualBattleReceiver) damageOverride(unit missionUnit, value float32) error {
	binding, err := r.host.missionBinding(unit)
	if err != nil {
		return err
	}
	binding.unitDamageOverride = value
	return nil
}
func (r visualBattleReceiver) resolve(unit missionUnit) error {
	_, err := r.host.missionBinding(unit)
	return err
}
func (r visualBattleReceiver) sub(unit missionUnit, index int) (visualBattleSub, bool, error) {
	binding, err := r.host.missionBinding(unit)
	if err != nil {
		return nil, false, err
	}
	runtime, err := binding.unitSubOwner()
	if err != nil {
		return nil, false, err
	}
	if runtime.generation == 0 {
		err = Check(r.provider)
	} else {
		err = r.host.unitFrameQueries(r.provider, binding, nil).check()
	}
	if err != nil {
		return nil, false, err
	}
	if index < 0 {
		return nil, false, errors.New("negative Battle Sub iterator")
	}
	if index >= len(runtime.subs) {
		return nil, false, nil
	}
	sub := runtime.subs[index]
	if sub == nil {
		return nil, false, errors.New("battle participant has no unit figure")
	}
	return visualBattleSubReceiver{r, unit, runtime, sub}, true, nil
}
func (r visualBattleReceiver) buildRounds(m *visualBattleMission) error {
	return m.buildRoundChoreography(r)
}

type visualBattleSubReceiver struct {
	receiver visualBattleReceiver
	unit     missionUnit
	runtime  *unitBodyRuntime
	sub      *unitSubRuntime
}

func (r visualBattleSubReceiver) query() (unitSubQueries, error) {
	binding, err := r.receiver.host.missionBinding(r.unit)
	if err != nil {
		return unitSubQueries{}, err
	}
	if binding.UnitBody == nil || binding.UnitBody.runtime != r.runtime || r.sub.owner != r.runtime {
		return unitSubQueries{}, errors.New("Battle descriptor outlived its physical Sub runtime")
	}
	q := r.receiver.host.unitFrameQueries(r.receiver.provider, binding, r.sub)
	return q, q.check()
}
func (r visualBattleSubReceiver) inactive() (bool, error) {
	q, err := r.query()
	if err != nil {
		return false, err
	}
	return q.sub.fields.Flags&0x200 != 0, nil
}
func (r visualBattleSubReceiver) actAsRanged() (bool, error) {
	q, err := r.query()
	if err != nil {
		return false, err
	}
	return q.artActAsRanged()
}
func (r visualBattleSubReceiver) combatExempt() (bool, error) {
	q, err := r.query()
	if err != nil {
		return false, err
	}
	return q.artCombatExempt()
}
func (r visualBattleSubReceiver) exchangeAngle() (float32, error) {
	q, err := r.query()
	if err != nil {
		return 0, err
	}
	return q.artExchangeAngle()
}
func (r visualBattleSubReceiver) combatFlag(value bool) error {
	q, err := r.query()
	if err != nil {
		return err
	}
	if value {
		q.sub.fields.Flags |= 0x800
	} else {
		q.sub.fields.Flags &^= 0x800
	}
	return nil
}
