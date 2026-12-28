//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "entities.h"
*/
import "C"

import (
	"errors"
	"math"
	"sync"
	"unsafe"

	"bonasusx5/internal/formation"
	"bonasusx5/internal/gamecore"
)

type EntityMotionKind int

const (
	NotifyMission   EntityMotionKind = C.X5_M_NOTIFY
	MoveToPlot      EntityMotionKind = C.X5_M_MOVE
	QueuePlot       EntityMotionKind = C.X5_M_QUEUE
	ExecuteMovement EntityMotionKind = C.X5_M_EXECUTE
	CancelBattle    EntityMotionKind = C.X5_M_CANCEL_BATTLE
	PlayMission     EntityMotionKind = C.X5_M_DEFINITION
)

type EntityMotion struct {
	definition                              *MissionDefinition
	Kind                                    EntityMotionKind
	Sequence, Entity, Generation            uint64
	Owner, Unit, Group, GroupTimer          int
	GroupBusy                               bool
	Requested, Mission, Event, MissionTicks int
	UnitX, UnitY, ToX, ToY                  int
	Seconds                                 float32
	Combat                                  bool
}

type EntityMotionFeed struct {
	mu         sync.Mutex
	pending    []EntityMotion
	generation uint64
	attached   bool
}

func (f *EntityMotionFeed) Drain() []EntityMotion {
	f.mu.Lock()
	list := f.pending
	f.pending = nil
	f.mu.Unlock()
	return list
}
func (f *EntityMotionFeed) publish(m EntityMotion) EntityMotion {
	f.mu.Lock()
	m.Generation = f.generation
	f.pending = append(f.pending, m)
	f.mu.Unlock()
	return m
}

func WithEntityMotionFeed(p gamecore.Provider, f *EntityMotionFeed, run func() error) error {
	if err := Check(p); err != nil {
		return err
	}
	registry := &activeClient.Load().host.entities
	if f == nil || run == nil || registry.motionFeed != nil {
		return errors.New("invalid or already attached entity motion feed")
	}
	f.mu.Lock()
	if f.attached || f.generation == math.MaxUint64 {
		f.mu.Unlock()
		return errors.New("entity feed generation unavailable")
	}
	f.attached = true
	f.generation++
	f.mu.Unlock()
	registry.motionFeed = f
	defer func() {
		registry.motionFeed = nil
		f.mu.Lock()
		f.attached = false
		f.mu.Unlock()
	}()
	return run()
}

//export x5_entity_motion
func x5_entity_motion(token C.uintptr_t, holder unsafe.Pointer, op, request, x, y C.int, seconds C.float, combat C.int) {
	h := entityHost(token)
	if h == nil {
		return
	}
	if err := h.captureMotion(holder, EntityMotionKind(op), int(request), int(x), int(y), float32(seconds), combat != 0); err != nil {
		h.fail(err)
	}
}

func (h *services) captureMotion(holder unsafe.Pointer, kind EntityMotionKind, request, x, y int, seconds float32, combat bool) error {
	registry := &h.entities
	binding := registry.byHolder[holder]
	if binding == nil || binding.Kind != UnitEntity {
		return errors.New("motion references an unbound SDK unit")
	}
	if kind < NotifyMission || kind > CancelBattle || seconds < 0 || math.IsNaN(float64(seconds)) || math.IsInf(float64(seconds), 0) {
		return errors.New("invalid entity motion")
	}
	p := activeClient.Load().provider
	current := binding.UnitBody != nil && binding.UnitBody.runtime != nil
	var notified unitNotifyObservation
	selectionNotify := kind == NotifyMission && (request == 45 || request == 46)
	if kind == CancelBattle {

		err := h.visualMissions.remove(missionUnit{sdk: binding.sdk, serial: binding.Serial})
		if err != nil {
			return errors.Join(err, h.unitPartial(binding, nil, err))
		}
	}
	if kind != CancelBattle && (current || selectionNotify) {
		query, err := h.unitParentQueries(p, binding)
		if err != nil {
			return err
		}
		switch kind {
		case NotifyMission:
			notified, err = h.observeCurrentNotify(query, int32(request))
		case MoveToPlot, QueuePlot:
			err = h.placeCurrentUnit(binding, x, y, true)
		case ExecuteMovement:
			err = h.executeCurrentUnit(query, seconds, combat)
			registry.unitPresentation.Post(formation.UnitEvent{Op: formation.UnitMove, Current: true, Serial: binding.Serial, Generation: binding.UnitBody.Generation})
		}
		if err != nil && selectionNotify {

			return errors.Join(err, h.unitPartial(binding, nil, err))
		}
		if err = h.unitPartial(binding, nil, err); err != nil {
			return err
		}
	}
	var q C.x5_motion_source
	var f C.x5_failure
	if C.x5_entity_source_v1(p.Handle, p.Base, C.uintptr_t(binding.sdk), C.int(kind), C.int(request), truth(binding.Selected), truth(registry.motionFeed != nil && !current && !notified.Observed), &q, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	m := EntityMotion{Kind: kind, Entity: binding.Serial, Owner: int(q.owner), Unit: int(q.id), Group: int(q.group), GroupBusy: q.busy != 0, GroupTimer: int(q.timer), UnitX: int(q.x), UnitY: int(q.y), ToX: x, ToY: y, Seconds: seconds, Combat: combat, Requested: request, Mission: request, Event: -1}
	if kind == NotifyMission && !current && !notified.Observed {

		if request == -1 && registry.motionFeed != nil && q.group >= 0 && q.owner >= 0 {
			m.Mission = currentUnitMission(q, binding.Selected)
		}
		if m.Mission != -1 {
			var event, ticks C.int32_t
			if C.x5_entity_event_v1(p.Handle, p.Base, C.int(m.Mission), &event, &ticks, &f) == 0 {
				return errors.New(C.GoString(&f.text[0]))
			}
			m.Event, m.MissionTicks = int(event), int(ticks)
			if m.Mission == int(q.build_order) {
				m.Event = int(q.build_event)
			}
		}
	}
	if notified.Observed {
		m.Mission, m.Event = int(notified.Mission), int(notified.Event)
	}
	if !current && (kind == MoveToPlot || kind == QueuePlot) {
		if err := h.placeUnitFormation(binding, x, y, true); err != nil {
			return err
		}
	}
	if !current && kind == ExecuteMovement && binding.UnitBody != nil && h.plots.live && registry.unitPresentation != nil {
		var speed, pad C.float
		var quick C.int
		if C.x5_move_timing_v1(p.Handle, p.Base, C.uintptr_t(binding.sdk), truth(combat), &speed, &pad, &quick, &f) == 0 {
			return errors.New(C.GoString(&f.text[0]))
		}
		if err := Check(p); err != nil {
			return err
		}
		registry.unitPresentation.Post(formation.UnitEvent{Op: formation.UnitMove, Serial: binding.Serial, Generation: binding.UnitBody.Generation, Travel: &formation.Travel{Execute: &formation.MoveTiming{Seconds: seconds, Pad: float32(pad), MaxSpeed: float32(speed), Quick: quick != 0}}})
	}
	return registry.record(binding, m)
}

func currentUnitMission(q C.x5_motion_source, selected bool) int {
	if q.waiting != 0 && !selected {
		return int(q.fortify)
	}
	if q.build >= 0 {
		return int(q.build_mission)
	}
	return int(q.idle)
}

func (registry *entityRegistry) record(binding *entityBinding, m EntityMotion) error {
	if registry.motions == math.MaxUint64 {
		return errors.New("entity motion sequence overflow")
	}
	registry.motions++
	m.Sequence = registry.motions
	if registry.motionFeed != nil {
		m = registry.motionFeed.publish(m)
	}
	binding.LastMotion = m
	registry.lastMotion = m
	if registry.unitPresentation != nil && (m.Kind == PlayMission || m.Kind == CancelBattle) {
		op := formation.UnitAddMission
		if m.Kind == CancelBattle {
			op = formation.UnitCancelBattle
		}
		event := formation.UnitEvent{
			Op: op, Serial: binding.Serial,
			Mission: &formation.UnitMissionObservation{
				MotionSequence: m.Sequence, Owner: m.Owner, Unit: m.Unit,
				Mission: m.Mission, Definition: m.definition,
			},
		}
		if binding.UnitBody != nil {
			event.Generation = binding.UnitBody.Generation
			event.Current = binding.UnitBody.runtime != nil
		}

		registry.unitPresentation.Post(event)
	}
	return nil
}
