// SPDX-License-Identifier: MIT
package nap

import "slices"

type CurrentManagedMorphState struct {
	Controller, OwnerRecord           int
	SourceController                  int32
	SourceSHA256, SourceModel         string
	Created, Linked                   bool
	Flags, AuthoredFlags, MorphFlags  uint16
	Frequency, Phase, Start, Stop     float32
	First, Last, Accumulated, Scaled  float32
	Cursor                            int
	Forced                            bool
	Dirty, Additive, AlwaysUpdate     bool
	BoundTarget                       bool
	DataSourceRecord                  int32
	DataSourceSHA256, DataSourceModel string
	Relative                          bool
	Weights                           []float32
	DataInputs                        []*CurrentFloatInputState
	Inputs                            []CurrentMorphControllerInputState
	Issue                             string
}

type CurrentMorphControllerInputState struct {
	Slot            uint32
	Present         bool
	Kind            string
	SourceSHA256    string
	SourceRecord    int32
	Constructed     bool
	MorphTarget     *uint32 `json:",omitempty"`
	BlendTargetSlot int
	Float           *CurrentFloatInputState `json:",omitempty"`
}

func observeInputMorphTarget(id currentKFInputIdentity) *uint32 {
	if !id.constructed || id.file == nil || id.record < 0 || int(id.record) >= len(id.file.Records) || id.file.Records[id.record].Type != "NiMorphData" {
		return nil
	}
	value := id.morphTarget
	return &value
}

func observeMorphFloat(input *currentFloatState) *CurrentFloatInputState {
	if input == nil {
		return nil
	}
	return &CurrentFloatInputState{Value: input.value, Cursor: input.key, Last: input.last, CompactPose: input.source != nil && input.source.compactPose}
}

func (a *CurrentActor) MorphStates() []CurrentManagedMorphState {
	if a == nil || a.currentActorManager == nil || a.origin == nil {
		return nil
	}
	keys := make(map[int]bool)
	if p := a.origin.controls; p != nil {
		for id, control := range p.morphs {
			if control != nil {
				keys[int(id)] = true
			}
		}
	}
	for id, made := range a.created {
		if made.morph != nil || made.physical != nil && made.physical.morph != nil {
			keys[id] = true
		}
	}
	ordered := make([]int, 0, len(keys))
	for id := range keys {
		ordered = append(ordered, id)
	}
	slices.Sort(ordered)
	var out []CurrentManagedMorphState
	for _, id := range ordered {
		control, clock, err := a.managedMorph(int32(id))
		if err != nil {
			continue
		}
		value := CurrentManagedMorphState{Controller: id, OwnerRecord: int(control.clock.Target), SourceController: int32(id), DataSourceRecord: -1,
			Linked: control.linked, Flags: control.clock.Flags, MorphFlags: control.state.flags,
			Frequency: control.clock.Frequency, Phase: control.clock.Phase, Start: control.clock.Start, Stop: control.clock.Stop,
			First: clock.first, Last: clock.last, Accumulated: clock.accumulated, Scaled: clock.scaled, Cursor: clock.key, Forced: clock.forced,
			Dirty: control.state.dirty, Additive: control.state.additive, AlwaysUpdate: control.always, BoundTarget: control.state.boundTarget}
		if control.issue != nil {
			value.Issue = control.issue.Error()
		}
		var file *KFFile
		if made, ok := a.created[id]; ok {
			value.Created, value.OwnerRecord, value.SourceController = true, made.owner, -1
			for key, handle := range a.candidates {
				if handle != id {
					continue
				}
				file, value.SourceController = key.file, key.record
				if file != nil {
					value.SourceSHA256 = file.SHA256
					if key.record >= 0 && int(key.record) < len(file.Records) && file.Records[key.record].Controller != nil {
						value.AuthoredFlags = file.Records[key.record].Controller.Flags
					}
				}
				break
			}
		} else if a.origin.rig != nil {
			value.SourceModel = a.origin.rig.sourcePath
			records := a.origin.rig.geometry.Walk.Records
			if id >= 0 && id < len(records) && records[id].Clock != nil {
				value.AuthoredFlags = records[id].Clock.Flags
			}
		}
		if control.physical != nil && control.physical.target != nil {
			value.OwnerRecord = control.physical.target.source
		}
		data := control.state.data
		if data != nil {
			value.Relative, value.Weights = data.relative, slices.Clone(data.weights)
			if file != nil && data.life != nil {
				value.DataSourceRecord, value.DataSourceSHA256 = int32(data.record), file.SHA256
			} else if file != nil {
				if loaded := a.morphFiles[file]; loaded != nil {
					for record, candidate := range loaded.data {
						if candidate == data {
							value.DataSourceRecord, value.DataSourceSHA256 = record, file.SHA256
							break
						}
					}
				}
			} else if p := a.origin.controls; p != nil {
				for record, candidate := range p.morphData {
					if candidate == data {
						value.DataSourceRecord, value.DataSourceModel = record, value.SourceModel
						break
					}
				}
			}
			for _, input := range data.inputs {
				value.DataInputs = append(value.DataInputs, observeMorphFloat(input))
			}
		}
		for slot, input := range control.state.inputs {
			state := CurrentMorphControllerInputState{Slot: uint32(slot), SourceRecord: -1, BlendTargetSlot: -1}
			switch input := input.(type) {
			case *currentFloatState:
				if input != nil {
					state.Present, state.Kind, state.Float = true, "NiFloatInterpolator", observeMorphFloat(input)
					if input.source != nil {
						state.SourceRecord = input.source.record
						if input.source.compactPose {
							state.Kind = "NiBSplineCompFloatInterpolator"
						}
					}
					if file != nil {
						state.SourceSHA256 = file.SHA256
					}
					if data != nil {
						for target, owned := range data.inputs {
							if owned == input {
								index := uint32(target)
								state.SourceRecord, state.Constructed, state.MorphTarget = value.DataSourceRecord, true, &index
								break
							}
						}
					}
				}
			case *currentBlend:
				if input != nil {
					state.Present, state.Kind = true, "NiBlendFloatInterpolator"
					if producer := a.controllers[id]; producer != nil {
						for target, candidate := range producer.targets {
							if candidate.blend == input {
								state.BlendTargetSlot = target
								break
							}
						}
					}
				}
			}
			value.Inputs = append(value.Inputs, state)
		}
		out = append(out, value)
	}
	return out
}
