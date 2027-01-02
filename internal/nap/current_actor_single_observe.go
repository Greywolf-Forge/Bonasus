// SPDX-License-Identifier: MIT
package nap

import "slices"

type CurrentManagedSingleState struct {
	AttachedRoot                     int `json:",omitempty"`
	Controller, OwnerRecord          int
	Kind, SourceSHA256               string
	SourceController                 int32
	Created, InputReady              bool
	Flags, AuthoredFlags             uint16
	Frequency, Phase, Start, Stop    float32
	First, Last, Accumulated, Scaled float32
	Cursor                           int
	Forced                           bool
	HasColorTarget                   bool
	ColorTarget                      uint16
	ControllerID                     string
	Texture                          *CurrentTextureControllerSelectorState `json:",omitempty"`
}

type CurrentTextureControllerSelectorState struct {
	Shader    bool
	Slot      uint16
	Operation uint32
}

func (a *currentControllerBank) observeManagedSingle(id int32) *CurrentManagedSingleState {
	kind := a.controllerKind(id)
	if kind != "NiAlphaController" && kind != "NiVisController" && kind != "NiMaterialColorController" && kind != "NiTextureTransformController" {
		return nil
	}
	out := &CurrentManagedSingleState{Controller: int(id), OwnerRecord: -1, Kind: kind, SourceController: id}
	var clock *KFController
	var state *inlineState
	physical := false
	if producer := a.controllers[int(id)]; producer != nil && producer.physical != nil {
		c := producer.physical
		physical = true
		clock, state = &c.clock, c.state
		out.InputReady = c.singleBlend != nil
		out.Created = c.kfSingle
		out.SourceController = int32(c.record)
		if c.target != nil {
			out.OwnerRecord = c.target.source
		} else if c.propertyTarget != nil && a.origin.controls != nil && a.origin.controls.Pose != nil {
			for owner, material := range a.origin.controls.Pose.materials {
				if material == c.propertyTarget.material {
					out.OwnerRecord = int(owner)
					break
				}
			}
		}
		records := a.origin.rig.geometry.Walk.Records
		if c.record >= 0 && c.record < len(records) && records[c.record].Clock != nil {
			out.AuthoredFlags = records[c.record].Clock.Flags
		}
		if state == nil {
			return nil
		}
	} else if made, ok := a.created[int(id)]; ok {
		if made.single == nil {
			return nil
		}
		out.Created, out.InputReady, out.OwnerRecord = true, made.single.inputReady, made.owner
		clock, state = &made.single.clock, &made.single.state
		out.SourceController = -1
		for key, handle := range a.candidates {
			if handle != int(id) {
				continue
			}
			out.SourceController = key.record
			if key.file != nil {
				out.SourceSHA256 = key.file.SHA256
				if key.record >= 0 && int(key.record) < len(key.file.Records) && key.file.Records[key.record].Controller != nil {
					out.AuthoredFlags = key.file.Records[key.record].Controller.Flags
				}
			}
			break
		}
	} else {
		records := a.origin.rig.geometry.Walk.Records
		if id < 0 || int(id) >= len(records) || records[id].Clock == nil {
			return nil
		}
		clock = records[id].Clock
		out.AuthoredFlags, out.OwnerRecord = clock.Flags, int(clock.Target)
		p := a.origin.controls
		if p == nil {
			return nil
		}
		if p.source != nil {
			for index, channel := range p.source.channels {
				if channel.controller == id && index < len(p.states) {
					state = &p.states[index]
					break
				}
			}
		}
		if state == nil {
			state = p.managedStates[id]
		}
		if state == nil {
			return nil
		}
		if producer := a.controllers[int(id)]; producer != nil && len(producer.targets) == 1 && producer.targets[0].blend != nil {
			out.InputReady = true
		}
	}
	if kind == "NiMaterialColorController" {
		selector, err := a.materialColorSelector(id)
		if err != nil {
			return nil
		}
		out.HasColorTarget, out.ColorTarget = true, selector
		out.ControllerID = currentMaterialColorDescriptor(selector)
		if !out.Created && !physical {

			record := &a.origin.rig.geometry.Walk.Records[id]
			version := a.origin.rig.geometry.Header.VersionCode
			if record.Animation != nil && record.Animation.Version != 0 {
				version = record.Animation.Version
			}
			loaded, _, err := loadCurrentMaterialColor(*record.Clock, version, record.ColorTarget)
			if err != nil {
				return nil
			}
			clock = &loaded
		}
	}
	if kind == "NiTextureTransformController" {
		var suffix *currentTextureController
		if made, ok := a.created[int(id)]; ok {
			suffix = made.single.texture
		} else {
			p := a.origin.controls
			suffix = p.textureControllers[id]
			record := &a.origin.rig.geometry.Walk.Records[id]
			if record.Animation == nil {
				return nil
			}
			loaded, err := loadCurrentTextureClock(*record.Clock, record.Animation.Version)
			if err != nil {
				return nil
			}
			clock = &loaded
		}
		if suffix == nil {
			return nil
		}
		out.Texture = &CurrentTextureControllerSelectorState{suffix.shader, suffix.slot, suffix.operation}
		if descriptor, err := currentTextureControllerDescriptor(suffix.shader, suffix.slot, suffix.operation); err == nil {
			out.ControllerID = descriptor
		}
	}
	out.Flags = clock.Flags
	if out.InputReady {
		out.Flags |= 0x20
	}
	out.Frequency, out.Phase, out.Start, out.Stop = clock.Frequency, clock.Phase, clock.Start, clock.Stop
	out.First, out.Last, out.Accumulated, out.Scaled = state.first, state.last, state.accumulated, state.scaled
	out.Cursor, out.Forced = state.key, state.forced
	return out
}

func (a *CurrentActor) SingleStates() []CurrentManagedSingleState {
	var out []CurrentManagedSingleState
	for bank := range a.sequenceBanks {
		keys := make([]int, 0, len(bank.controllers))
		for id := range bank.controllers {
			keys = append(keys, id)
		}
		slices.Sort(keys)
		for _, id := range keys {
			if state := bank.observeManagedSingle(int32(id)); state != nil {
				if bank != a.currentControllerBank {
					state.AttachedRoot = bank.origin.root
				}
				out = append(out, *state)
			}
		}
	}
	return out
}
