//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import "fmt"

func (h *services) missionEffectFrame(o *missionEffectTraceObservation) {
	if frame := h.unitFrame.activeFrame; frame != nil {
		o.FrameKnown = true
		o.FrameIncarnation, o.FrameOrdinal = frame.Incarnation, frame.Ordinal
	}
}

func (h *services) traceMissionAssociation(effect *ordinaryEffectInstance, sub *unitSubRuntime, err error) {
	if !traceMissionEffects || (effect.mission == nil && err == nil) {
		return
	}
	o := missionEffectObservation("association", effect, effect.model)
	o.SourceSub = fmt.Sprintf("%p", sub)
	o.SDKUnit = fmt.Sprintf("%#x", sub.owner.binding.sdk)
	o.UnitSerial, o.UnitIncarnation = sub.owner.binding.Serial, sub.owner.incarnation
	o.UnitGeneration, o.MemberOrdinal = sub.owner.generation, sub.ordinal

	if mission, ok := effect.mission.(*visualBattleMission); ok {
		o.Base = fmt.Sprintf("%p", &mission.visualMissionEffects)
		o.MissionKnown, o.MissionKind, o.MissionCode = true, mission.definition.Kind, mission.definition.Mission
	}
	h.missionEffectFrame(&o)
	if err != nil {
		o.Error = err.Error()
	}
	emitMissionEffectObservation(o)
}

func (h *services) beginMissionModelRetirement(model *ordinaryEffectModel) func(error) {
	if !traceMissionEffects {
		return nil
	}

	o := missionEffectObservation("model_retire", nil, model)
	return func(err error) {
		h.missionEffectFrame(&o)
		if err != nil {
			o.Error = err.Error()
		}
		emitMissionEffectObservation(o)
	}
}
