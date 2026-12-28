//go:build bts319 && linux && amd64 && cgo

package session

/*
#include <stdlib.h>
#include "battle.h"
#include "entities.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"
)

func (m EntityMotion) Definition() (MissionDefinition, bool) {
	if m.definition == nil {
		return MissionDefinition{}, false
	}
	return m.definition.Clone(), true
}

//export x5_entity_definition
func x5_entity_definition(token C.uintptr_t, borrowed unsafe.Pointer) {
	h := entityHost(token)
	if h == nil {
		return
	}
	if err := h.captureDefinition(borrowed); err != nil {
		h.fail(err)
	}
}

func (h *services) captureDefinition(borrowed unsafe.Pointer) error {
	p := activeClient.Load().provider
	var v C.x5_battle_copy
	var f C.x5_failure
	if C.x5_battle_read(p.Handle, p.Base, borrowed, &v, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	defer C.free(unsafe.Pointer(v.rounds))
	d := MissionDefinition{Kind: DefinitionKind(v.kind), Mission: int(v.mission), Seconds: float32(v.seconds), Plot: [2]int{int(v.x), int(v.y)}, HasPlot: v.has_plot != 0, AdvanceSquare: v.advance != 0, RangedRounds: int(v.ranged), MeleeRounds: int(v.melee)}
	a := h.entities.byHolder[v.units[0]]
	if a == nil || a.Kind != UnitEntity {
		return errors.New("mission attacker has no active entity")
	}
	var units [2]missionUnit
	for i, holder := range v.units {
		id := MissionParticipant{Owner: int(v.owner[i]), Unit: int(v.id[i])}
		if holder != nil {
			b := h.entities.byHolder[holder]
			if b == nil || b.Kind != UnitEntity || b.sdk != uintptr(v.sdk_units[i]) {
				return errors.New("mission participant has no active entity")
			}
			id.Entity = b.Serial
			units[i] = missionUnit{sdk: b.sdk, serial: b.Serial}
		}
		d.Participants[i] = id
		d.FirstStrikes[i] = int(v.first_strikes[i])
		d.AirDamage[i] = int(v.air_damage[i])
		for j, n := range v.damage[i] {
			d.Damage[i][j] = int(n)
		}
	}
	for _, round := range unsafe.Slice(v.rounds, int(v.count)) {
		row := BattleRound{Wave: int(round.wave), Ranged: round.ranged != 0}
		for i := range row.Alive {
			row.Alive[i] = int(round.alive[i])
			row.Killed[i] = int(round.killed[i])
		}
		d.Rounds = append(d.Rounds, row)
	}
	if err := h.appendVisualMission(p, d, units, uintptr(v.plot)); err != nil {
		err = fmt.Errorf("visual mission kind=%d mission=%d attackerSerial=%d defenderSerial=%d: %w", d.Kind, d.Mission, units[0].serial, units[1].serial, err)

		for _, unit := range units {
			if binding, e := h.missionBinding(unit); e == nil && binding.UnitBody != nil && binding.UnitBody.runtime != nil {
				err = errors.Join(err, h.unitPartial(binding, nil, err))
			}
		}
		return err
	}
	var event, ticks C.int32_t
	if C.x5_entity_event_v1(p.Handle, p.Base, C.int(v.mission), &event, &ticks, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	var q C.x5_motion_source
	if C.x5_entity_source_v1(p.Handle, p.Base, C.uintptr_t(a.sdk), C.int(PlayMission), C.int(v.mission), truth(a.Selected), 0, &q, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	m := EntityMotion{Kind: PlayMission, Entity: a.Serial, Owner: int(q.owner), Unit: int(q.id), Group: int(q.group), GroupBusy: q.busy != 0, GroupTimer: int(q.timer), UnitX: int(q.x), UnitY: int(q.y), ToX: int(v.x), ToY: int(v.y), Seconds: float32(v.seconds), Requested: int(v.mission), Mission: int(v.mission), Event: int(event), MissionTicks: int(ticks), definition: &d}
	return h.entities.record(a, m)
}
