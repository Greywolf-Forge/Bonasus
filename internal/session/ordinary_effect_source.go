// SPDX-License-Identifier: MIT
package session

import "errors"

func (e *ordinaryEffectInstance) associateUnitSource(source any, missions *visualMissionOwner, unit missionUnit) error {
	if e == nil || e.model == nil {
		return errors.New("effect: model has not been constructed")
	}
	e.model.source = source
	if source == nil {
		return nil
	}
	return e.associateUnitMission(missions, unit)
}

func (e *ordinaryEffectInstance) associateUnitMission(missions *visualMissionOwner, unit missionUnit) error {
	if missions == nil {
		return errors.New("effect: visual mission owner is missing")
	}
	selected, err := missions.first(unit)
	if err != nil {
		return err
	}
	e.mission = selected
	if selected != nil {
		return selected.appendEffect(e)
	}
	return nil
}
