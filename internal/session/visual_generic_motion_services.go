//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/formation"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/terrain"
)

func (r visualGenericReceiver) resolveGeneric(unit missionUnit) error { return r.resolve(unit) }

func (r visualGenericReceiver) unitPlot(unit missionUnit) (uintptr, error) {
	q, err := r.query(unit)
	if err != nil {
		return 0, err
	}
	q, err = q.currentPlot()
	return q.plot, err
}
func (r visualGenericReceiver) direction(unit missionUnit, from, to uintptr) (int32, error) {
	q, err := r.query(unit)
	if err != nil {
		return 0, err
	}
	q.plot = from
	other := q
	other.plot = to
	return q.estimateDirection(other)
}
func (r visualGenericReceiver) layout(unit missionUnit, event, direction int32) error {
	q, err := r.query(unit)
	if err != nil {
		return err
	}
	return r.host.layoutCurrentUnitSource(q, event, direction, false, false, q.currentPlot)
}
func (r visualGenericReceiver) animationSpeed(unit missionUnit) (float32, error) {
	q, err := r.query(unit)
	if err != nil {
		return 0, err
	}
	return q.animationSpeed()
}
func (r visualGenericReceiver) subAlive(unit missionUnit) (int32, error) {
	q, err := r.query(unit)
	if err != nil {
		return 0, err
	}
	return q.subAlive()
}
func (r visualGenericReceiver) activeCount(unit missionUnit) (int, error) {
	q, err := r.query(unit)
	if err != nil {
		return 0, err
	}
	runtime, err := q.binding.unitSubOwner()
	if err != nil {
		return 0, err
	}
	return runtime.damageActiveCount()
}
func (r visualGenericReceiver) parentTimeZero(unit missionUnit) error {
	q, err := r.query(unit)
	if err != nil {
		return err
	}
	return r.host.advanceUnitParent(q.binding, q, 0)
}
func (r visualGenericSubReceiver) predictedYaw() (float32, error) {
	q, err := r.query()
	if err != nil {
		return 0, err
	}
	local, err := q.sub.currentLocal()
	if err != nil {
		return 0, err
	}
	return predictUnitSubYaw(local, q.sub.queue), nil
}
func (r visualGenericSubReceiver) predictedPoint() ([3]float32, error) {
	q, err := r.query()
	if err != nil {
		return [3]float32{}, err
	}
	local, err := q.sub.currentLocal()
	if err != nil {
		return [3]float32{}, err
	}
	return predictUnitSubPoint(local, q.sub.queue), nil
}
func (r visualGenericSubReceiver) movement(start, target formation.Figure, speed float32, ground bool, duration *float32) error {
	q, err := r.query()
	if err != nil {
		return err
	}
	relief, ok := r.receiver.host.landscape.(*terrain.Relief)
	if !ok || relief == nil {
		return errors.New("generic mission movement lacks its actual map domain")
	}
	period, err := relief.CurrentMovementPeriod()
	if err != nil {
		return err
	}
	move, err := formation.NewSourceMovement(start, target, speed, period, ground, 0)
	if err != nil {
		return err
	}
	if duration != nil {
		if err := move.SourceDurationStore(*duration); err != nil {
			return err
		}
	}
	return q.sub.enqueue(unitSubCommand{kind: unitMovement, duration: move.SourceDuration(), movement: move, path: -1})
}

func (r visualGenericSubReceiver) queueDuration() (float32, error) {
	q, err := r.query()
	if err != nil {
		return 0, err
	}
	if _, err := q.sub.sourceQueue(); err != nil {
		return 0, err
	}
	return q.sub.queueDuration(), nil
}
func (r visualGenericSubReceiver) defaultEvent(event int32) error {
	q, err := r.query()
	if err != nil {
		return err
	}
	queue, err := q.sub.sourceQueue()
	if err != nil {
		return err
	}
	if queue.unitSubDefaultCommand == nil || queue.unitSubDefaultCommand.released {
		return errors.New("generic mission lost its physical default command")
	}
	q.sub.notify(event)
	return nil
}
func (r visualGenericSubReceiver) sequence(id int32) (bool, error) {
	q, err := r.query()
	if err != nil {
		return false, err
	}
	wrapper := q.sub.association.wrapper
	if wrapper == nil {
		return false, nil
	}
	actor := wrapper.Actor()
	if actor == nil {
		return false, errors.New("mission animation lost its actor")
	}
	tool := actor.BorrowKFM()

	if uint32(id) > 0xffff {
		return false, &nap.UnsupportedCurrent{Operation: "mission requires a full-width KFM definition lookup"}
	}
	_, present, err := tool.Action(uint16(id))
	return present, err
}
func (r visualGenericSubReceiver) dead() error {
	q, err := r.query()
	if err != nil {
		return err
	}
	q.sub.fields.Flags |= 0x200
	return nil
}
func (r visualGenericSubReceiver) cameraCommand() error {
	q, err := r.query()
	if err != nil {
		return err
	}
	return q.sub.enqueue(unitSubCommand{kind: unitCameraCommand})
}

var _ visualGenericMotionCalls = visualGenericReceiver{}
var _ visualGenericMotionSub = visualGenericSubReceiver{}
