// SPDX-License-Identifier: MIT
package nap

import "slices"

type CurrentBlendState struct {
	AttachedRoot                                             int `json:",omitempty"`
	Controller, TargetSlot, Object                           int
	Kind                                                     string
	Flags, Count, Single                                     uint8
	HighPriority, NextPriority                               int8
	SingleTime, Last, FloatValue, HighSum, NextSum, HighEase float32
	BoolValue                                                byte
	Point3Value                                              [3]float32
	Point3HasValue                                           bool
	Light                                                    *CurrentManagedLightState  `json:",omitempty"`
	ControllerClock                                          *CurrentManagedSingleState `json:",omitempty"`
	Inputs                                                   []CurrentBlendInputState
}
type CurrentBlendInputState struct {
	Slot                           uint8
	Active                         bool
	Sequence                       uint16
	SourceSHA256                   string
	SourceRecord                   int32
	Constructed                    bool
	MorphTarget                    *uint32 `json:",omitempty"`
	Priority                       int8
	Weight, Normalized, Ease, Time float32
	Bool                           *CurrentBoolInputState
	Float                          *CurrentFloatInputState  `json:",omitempty"`
	Point3                         *CurrentPoint3InputState `json:",omitempty"`
	LookAt                         *CurrentLookAtInputState `json:",omitempty"`
}

type CurrentFloatInputState struct {
	Value       float32
	Cursor      int
	Last        float32
	CompactPose bool `json:",omitempty"`
}

type CurrentBoolInputState struct {
	Value    byte
	Cursor   int
	Last     float32
	Timeline *CurrentBoolTimelineState `json:",omitempty"`
}

func (a *CurrentActor) BlendStates() []CurrentBlendState {
	return a.blendStates(nil)
}

func (a *CurrentActor) blendStates(banks map[*currentBlend][]int) []CurrentBlendState {
	var out []CurrentBlendState
	for bank := range a.sequenceBanks {
		out = a.appendBlendStates(out, bank, banks)
	}
	return out
}

func (a *CurrentActor) sequenceBanks(yield func(*currentControllerBank) bool) {
	if a == nil || a.currentActorManager == nil || a.currentControllerBank == nil || !yield(a.currentControllerBank) {
		return
	}
	if a.origin != nil && a.origin.tree != nil {
		for _, origin := range a.origin.tree.imports {
			b := origin.managed
			if b != a.currentControllerBank && a.ownsSequenceBank(b) && !yield(b) {
				return
			}
		}
	}
}

func (a *CurrentActor) appendBlendStates(out []CurrentBlendState, bank *currentControllerBank, banks map[*currentBlend][]int) []CurrentBlendState {
	keys := make([]int, 0, len(bank.controllers))
	for id := range bank.controllers {
		keys = append(keys, id)
	}
	slices.Sort(keys)
	for _, id := range keys {
		controller := bank.controllers[id]
		for targetIndex, target := range controller.targets {
			b := target.blend
			if b == nil {
				continue
			}
			v := CurrentBlendState{Controller: id, TargetSlot: targetIndex, Object: target.object, Kind: bank.controllerKind(int32(id)), Flags: b.flags, Count: b.count, Single: b.single, HighPriority: b.high, NextPriority: b.next, SingleTime: b.singleTime, Last: b.last, FloatValue: b.floatValue, BoolValue: b.boolValue, HighSum: b.highSum, NextSum: b.nextSum, HighEase: b.highEase}
			if bank != a.currentControllerBank {
				v.AttachedRoot = bank.origin.root
			}
			v.Point3Value, v.Point3HasValue = b.pointValue, b.pointHas
			v.Light = bank.observeManagedLight(int32(id))
			v.ControllerClock = bank.observeManagedSingle(int32(id))
			if v.ControllerClock != nil {
				v.ControllerClock.AttachedRoot = v.AttachedRoot
			}
			for index, input := range b.slots {
				s := CurrentBlendInputState{Slot: uint8(index), Active: input.track != nil, Sequence: CurrentNoSequence, SourceRecord: -1, Priority: input.priority, Weight: input.weight, Normalized: input.normalized, Ease: input.ease, Time: input.time}
				if input.track != nil {
					identity := input.track.sourceInput
					s.SourceRecord, s.Constructed = identity.record, identity.constructed
					s.MorphTarget = observeInputMorphTarget(identity)
					if identity.file != nil {
						s.SourceSHA256 = identity.file.SHA256
					}
					if state := a.bools[identity]; state != nil {
						s.Bool = observeCurrentBoolInput(state)
					}
					if state := a.floats[identity]; state != nil {
						s.Float = &CurrentFloatInputState{Value: state.value, Cursor: state.key, Last: state.last, CompactPose: state.source != nil && state.source.compactPose}
					}
					if state := a.points[identity]; state != nil {
						s.Point3 = &CurrentPoint3InputState{Value: state.value, Cursor: state.key, Last: state.last, CompactPose: state.source != nil && state.source.compactPose}
					}
					s.LookAt = a.observeLookAtInput(identity)
					for _, sequence := range a.sequences {
						if sequence == nil {
							continue
						}
						for _, attachment := range sequence.attachments {
							if attachment.controller == id && (attachment.producer == nil || attachment.producer == controller) && attachment.target == targetIndex && attachment.slot == uint8(index) {
								s.Sequence = sequence.id
							}
						}
					}
				}
				v.Inputs = append(v.Inputs, s)
			}
			if banks != nil {
				banks[b] = append(banks[b], len(out))
			}
			out = append(out, v)
		}
	}
	return out
}

type CurrentActorEffects struct {
	SequenceAttachCalls, SequenceDetachCalls, SequencePublications, Callbacks, CallbackRebuilds uint64
	LastWeight, LastEase, LastTime                                                              float32
}

func (a *CurrentActor) Effects() CurrentActorEffects { return a.effects }
