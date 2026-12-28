// SPDX-License-Identifier: MIT
package session

import (
	"encoding/json"
	"fmt"
	"os"
)

var traceMissionEffects = os.Getenv("X5_TRACE_MISSION_EFFECT") == "1"

type missionEffectTraceObservation struct {
	Phase, Reason, Owner, Mission, Base, Wrapper, Model, Current, Path string
	SourceSub, SDKUnit                                                 string
	EffectID                                                           int
	UnitGeneration                                                     uint64
	MemberOrdinal                                                      int
	MissionKnown                                                       bool
	MissionKind                                                        DefinitionKind
	MissionCode                                                        int
	UnitSerial                                                         uint64
	UnitIncarnation                                                    uint32
	FrameKnown                                                         bool
	FrameIncarnation                                                   uint32
	FrameOrdinal                                                       uint64
	ListEntries                                                        int
	ModelCleared, BaseComplete                                         bool
	Error                                                              string
}

func missionEffectObservation(phase string, effect *ordinaryEffectInstance, model *ordinaryEffectModel) missionEffectTraceObservation {
	o := missionEffectTraceObservation{Phase: phase}
	if effect != nil {
		o.Wrapper, o.EffectID = fmt.Sprintf("%p", effect), effect.id
		if effect.mission != nil {
			o.Mission = fmt.Sprintf("%p", effect.mission)
		}
	}
	if model != nil {
		o.Model = fmt.Sprintf("%p", model)
		if model.origin != nil {
			o.Current = fmt.Sprintf("%v", model.origin.Identity())
		}
		if model.asset != nil {
			o.Path = model.asset.Path
		}
	}
	return o
}

func emitMissionEffectObservation(o missionEffectTraceObservation) {
	if line, err := json.Marshal(o); err == nil {
		fmt.Fprintf(os.Stderr, "X5_MISSION_EFFECT %s\n", line)
	}
}

func beginMissionEffectRetirement(reason string, owner *triggeredEffectOwner, value triggeredEffectObject) func(error) {
	if !traceMissionEffects {
		return nil
	}
	effect, ok := value.(*ordinaryEffectInstance)
	if !ok || effect == nil {
		return nil
	}
	o := missionEffectObservation("retire_begin", effect, effect.model)
	o.Owner, o.Reason = fmt.Sprintf("%p", owner), reason
	emitMissionEffectObservation(o)
	return func(err error) {
		o.Phase = "retire_end"
		o.ModelCleared = effect.model == nil
		if err != nil {
			o.Error = err.Error()
		}
		emitMissionEffectObservation(o)
	}
}

func traceMissionBase(m *visualMissionEffects, phase string, effect *ordinaryEffectInstance, err error) {
	if !traceMissionEffects {
		return
	}
	var model *ordinaryEffectModel
	if effect != nil {
		model = effect.model
	}
	o := missionEffectObservation(phase, effect, model)
	o.Base, o.ListEntries, o.BaseComplete = fmt.Sprintf("%p", m), len(m.values), m.destroyed
	if err != nil {
		o.Error = err.Error()
	}
	emitMissionEffectObservation(o)
}
