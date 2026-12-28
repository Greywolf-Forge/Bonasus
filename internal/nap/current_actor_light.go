// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
)

func (a *currentActorManager) bindLightTarget(sequence *currentActorSequence, target int, track *trackBinding) (bool, error) {
	i := a.origin
	if _, err := i.tree.currentLightForWrite(target); err != nil {
		return false, unsupportedCurrent("managed %s target is not a retained NiLight", track.controllerKind)
	}
	owner := i.tree.nodes[target].source
	chain, err := a.controllerChain(owner)
	if err != nil {
		return false, err
	}
	selected := int32(-1)
	for _, id := range chain {
		if a.controllerKind(id) != track.controllerKind || a.removed[int(id)] {
			continue
		}
		if track.controllerKind == "NiLightColorController" {
			selector := uint16(0)
			if control := i.lightControls[id]; control != nil {
				selector = control.channel.colorTarget
			} else if int(id) < len(i.rig.geometry.Walk.Records) {
				selector = i.rig.geometry.Walk.Records[id].ColorTarget
			} else {
				return false, errors.New("created CURRENT light lost its selector")
			}
			name := "Diffuse"
			if selector&1 != 0 {
				name = "Ambient"
			}
			if name != track.controllerID {
				continue
			}
		} else if track.controllerID != "" {
			continue
		}
		selected = id
		break
	}
	if selected < 0 {
		if a.savedController(sequence, track) != nil {
			return false, unsupportedCurrent("CURRENT retained light target requires its typed transfer receiver")
		}
		if track.sourceController < -1 {
			return false, errors.New("invalid managed light candidate reference")
		}
		if track.sourceController >= 0 {
			return false, unsupportedCurrent("managed light requires its serialized KF controller candidate")
		}

		a.retainUnboundSequenceBinding(sequence, track)
		return false, nil
	}
	producer := a.controllers[int(selected)]
	if producer == nil {
		producer = &currentManagedController{source: int(selected), bank: a.currentControllerBank}
		a.controllers[int(selected)] = producer
	}
	if i.lightControls[selected] == nil {
		record := &i.rig.geometry.Walk.Records[selected]
		clock := record.Clock
		if clock == nil || clock.Target != int32(owner) || !finite32(clock.Frequency) || !finite32(clock.Phase) || !finite32(clock.Start) || !finite32(clock.Stop) {
			return false, errors.New("invalid managed light controller clock")
		}
		if recordLink(*record, "controller-data") >= 0 || i.rig.geometry.Header.VersionCode != 0 && i.rig.geometry.Header.VersionCode < 0x0a01006d {
			return false, unsupportedCurrent("managed light requires its legacy controller Load/Link")
		}
		current := *clock
		current.Flags |= 0x80
		i.lightControls[selected] = &currentLightController{source: int32(owner), channel: inlineChannel{controller: selected, node: owner, property: -1, color: track.controllerKind == "NiLightColorController", colorTarget: record.ColorTarget & 1, clock: current}, state: newInlineState(current)}
	}

	a.bindTarget(sequence, producer, 0, target, track)
	i.lightControls[selected].channel.clock.Flags |= 0x20
	delete(i.controllerIssues, selected)
	return false, nil
}

func (a *currentControllerBank) sampleManagedLight(id int32, producer *currentManagedController) error {
	control := a.origin.lightControls[id]
	if control == nil {
		return errors.New("managed light has no physical controller state")
	}
	control.state.scaled = currentBlendUnset
	if len(producer.targets) != 1 || producer.targets[0].blend == nil {
		return errors.New("managed light lacks its physical typed blend")
	}
	blend := producer.targets[0].blend
	var scalar float32
	var point [3]float32
	var valid bool
	var err error
	if control.channel.color {
		point, valid, err = blend.samplePoint3(control.state.scaled, a.actor.points.sample)
	} else {
		scalar, valid, err = blend.sampleFloat(control.state.scaled, a.actor.sampleInputFloat)
	}
	if err != nil || !valid {
		return err
	}

	if control.source < 0 {
		return nil
	}
	target := a.origin.lightValues[control.source]
	if control.channel.color {
		return writeCurrentLightColor(target, control.channel.colorTarget, point)
	}
	return writeCurrentLightDimmer(target, scalar)
}
