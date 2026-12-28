//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/formation"
	"bonasusx5/internal/nap"
)

type unitSubDefaultKind uint8

const (
	unitDefaultAnimation unitSubDefaultKind = iota
	unitDefaultPatrol
)

type unitPatrolConstructorCalls interface {
	missionEvent(int32) (int32, error)
	defineFloat(string) (float32, error)
	plotSize() (float32, error)
	random() (float32, error)
	plotPoint(uintptr) ([3]float32, error)
}

func (d *unitSubDefaultCommand) constructNormal(missionEvent func(int32) (int32, error)) error {
	if d == nil || d.released || missionEvent == nil {
		return errors.New("default constructor lacks its actual allocation/getter")
	}
	event, err := missionEvent(42)
	if err != nil {
		return err
	}
	d.defaultEvent, d.defaultComplete = event, false
	return nil
}

func (d *unitSubDefaultCommand) constructPatrol(plot uintptr, calls unitPatrolConstructorCalls) error {
	if calls == nil {
		return errors.New("patrol constructor lacks its actual getters")
	}
	if err := d.constructNormal(calls.missionEvent); err != nil {
		return err
	}
	d.kind = unitDefaultPatrol
	speed, err := calls.defineFloat("AIR_PATROL_SPEED")
	if err != nil {
		return err
	}
	radius, err := calls.defineFloat("AIR_PATROL_RADIUS")
	if err != nil {
		return err
	}
	size, err := calls.plotSize()
	if err != nil {
		return err
	}
	if err := d.patrol.StorePeriod(speed, radius, size); err != nil {
		return err
	}
	draw, err := calls.random()
	if err != nil {
		return err
	}
	if err := d.patrol.StoreOffset(draw); err != nil {
		return err
	}
	point, err := calls.plotPoint(plot)
	if err != nil {
		return err
	}
	return d.patrol.BuildControls(point)
}

func (d *unitSubDefaultCommand) retireSourceDefault() error {
	if d == nil || d.released {
		return errors.New("default destructor reached a missing/released owner")
	}
	switch d.kind {
	case unitDefaultAnimation:
	case unitDefaultPatrol:
		d.patrol.ReleaseControls()
		d.kind = unitDefaultAnimation
	default:
		return &nap.UnsupportedCurrent{Operation: "Unit default destructor requires its actual vtable"}
	}
	d.released = true
	return nil
}

func (q *unitSubQueueOwner) replaceDefault(candidate *unitSubDefaultCommand) error {
	if q == nil || q.sub == nil || candidate == nil || candidate.released || q.unitSubDefaultCommand == candidate {
		return errors.New("default replacement lacks distinct actual owners")
	}
	if old := q.unitSubDefaultCommand; old != nil {
		if err := old.retireSourceDefault(); err != nil {
			return err
		}
		q.unitSubDefaultCommand = nil
	}
	q.unitSubDefaultCommand = candidate
	return nil
}

func (d *unitSubDefaultCommand) apply(sub *unitSubRuntime, call unitSubCall) error {
	if d == nil || d.released {
		return errors.New("default Apply reached a missing/released owner")
	}
	switch d.kind {
	case unitDefaultPatrol:
		return nil
	case unitDefaultAnimation:
		d.defaultComplete = false
		if d.defaultEvent == -1 || sub.fields.Flags&0x200 != 0 {
			return nil
		}
		path, err := call.queries.eventPath(d.defaultEvent)
		if err != nil {
			return err
		}
		return sub.startPath(path, true, call)
	default:
		return &nap.UnsupportedCurrent{Operation: "Unit default Apply requires its actual vtable"}
	}
}
func (sub *unitSubRuntime) restartDefault(call unitSubCall) error {
	q, err := sub.sourceQueue()
	if err != nil {
		return err
	}
	return q.unitSubDefaultCommand.apply(sub, call)
}
func (sub *unitSubRuntime) stepDefault(relative float32, call unitSubCall) error {
	q, err := sub.sourceQueue()
	if err != nil {
		return err
	}
	d := q.unitSubDefaultCommand
	if d == nil || d.released {
		return errors.New("default Step reached a missing/released owner")
	}
	switch d.kind {
	case unitDefaultAnimation:
		if d.defaultComplete {
			return d.apply(sub, call)
		}
		return nil
	case unitDefaultPatrol:
		r := visualGenericReceiver{visualBattleReceiver{call.queries.host, call.queries.provider}}
		return stepUnitPatrol(&d.patrol, relative,
			func(v [3]float32) ([3]float32, error) { return battleWrapDelta(r, v) },
			func(v [3]float32) error { return sub.setPosition(v, true, call) },
			func(yaw, bank float32) error { return sub.setHeading(yaw, bank, call) })
	default:
		return &nap.UnsupportedCurrent{Operation: "Unit default Step requires its actual vtable"}
	}
}

func stepUnitPatrol(p *formation.SourceAirPatrol, relative float32,
	wrap func([3]float32) ([3]float32, error),
	position func([3]float32) error, heading func(float32, float32) error) error {
	sample, err := p.StepSample(relative, wrap)
	if err != nil {
		return err
	}
	if err := position(sample.Point); err != nil {
		return err
	}
	yaw, bank, err := sample.Heading()
	if err != nil {
		return err
	}
	return heading(yaw, bank)
}
