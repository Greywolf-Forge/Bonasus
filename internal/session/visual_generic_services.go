//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
)

type visualGenericReceiver struct{ visualBattleReceiver }

func (r visualGenericReceiver) check() error {
	if err := Check(r.provider); err != nil {
		return err
	}
	if activeClient.Load().host != r.host {
		return errors.New("generic mission reached a foreign active SDK host")
	}
	return nil
}
func (r visualGenericReceiver) sub(unit missionUnit, index int) (visualGenericSub, bool, error) {
	value, present, err := r.visualBattleReceiver.sub(unit, index)
	if err != nil || !present {
		return nil, present, err
	}
	actual, ok := value.(visualBattleSubReceiver)
	if !ok {
		return nil, false, errors.New("generic mission lost its physical Sub adapter")
	}
	return visualGenericSubReceiver{actual}, true, nil
}
func (r visualGenericReceiver) reorder(unit missionUnit) error {
	q, err := r.query(unit)
	if err != nil {
		return err
	}
	return r.host.orderCurrentUnitSubs(q)
}
func (r visualGenericReceiver) effect(id int32, point [3]float32) error {
	if err := r.check(); err != nil {
		return err
	}
	disabled, err := ClientOption(r.provider, true, 6)
	if err != nil || disabled {
		return err
	}
	request, err := r.host.readOrdinaryEffectDefinition(r.provider, int(id))
	if err != nil {
		return err
	}
	request.Point, request.Rotation = point, 0
	_, err = r.host.constructOrdinaryEffect(r.provider, request)
	return err
}
func (r visualGenericReceiver) sound(point [3]float32) error {
	if err := r.check(); err != nil {
		return err
	}
	if !r.host.beginGeneralSound() {
		return nil
	}
	return r.host.submitGeneralSound(r.host.tags.NamedPlay("AS3D_UN_CITY_EXPLOSION", point))
}
func (r visualGenericReceiver) initializeMotion(m *visualGenericMission) error {
	return m.initializeMotion(r)
}

type visualGenericSubReceiver struct{ visualBattleSubReceiver }

func (r visualGenericSubReceiver) delay(seconds float32) error {
	q, err := r.query()
	if err != nil {
		return err
	}
	return q.sub.enqueue(unitSubCommand{kind: unitDelay, duration: seconds})
}
func (r visualGenericSubReceiver) path(path int32) error {
	q, err := r.query()
	if err != nil {
		return err
	}
	return q.sub.enqueue(unitSubCommand{kind: unitAnimationPath, path: path})
}
func (r visualGenericSubReceiver) mode(mode int32) error {
	q, err := r.query()
	if err != nil {
		return err
	}
	return q.sub.enqueue(unitSubCommand{kind: unitAnimationMode, mode: mode})
}

var _ visualGenericCalls = visualGenericReceiver{}
