// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

func currentTextureControllerDescriptor(shader bool, slot uint16, operation uint32) (string, error) {
	names := [...]string{"TT_TRANSLATE_U", "TT_TRANSLATE_V", "TT_ROTATE", "TT_SCALE_U", "TT_SCALE_V"}
	if operation >= uint32(len(names)) {
		return "", unsupportedCurrent("Texture operation %d lacks its initialized source descriptor", operation)
	}
	flag := 0
	if shader {
		flag = 1
	}
	return fmt.Sprintf("%d-%d-%s", flag, slot, names[operation]), nil
}

func (a *currentControllerBank) textureProperty(owner int) *NIFTexturingPropertyRaw {
	if a.origin == nil || a.origin.controls == nil || a.origin.controls.Pose == nil {
		return nil
	}
	records := a.origin.rig.geometry.Walk.Records
	if owner < 0 || owner >= len(records) || records[owner].Type != "NiTexturingProperty" {
		return nil
	}
	return a.origin.controls.Pose.textures[int32(owner)]
}
func (a *currentControllerBank) targetTextureController(value *currentTextureController, owner, object int) error {
	if property := a.textureProperty(owner); property != nil {
		value.setTarget(property)
		return nil
	}
	if !a.origin.tree.valid(object) {
		return errors.New("CURRENT Texture SetTarget lost its physical AV")
	}
	node := a.origin.tree.nodes[object]
	if node.origin != a.origin || node.source != owner {
		return errors.New("CURRENT Texture SetTarget selected a different physical owner")
	}
	value.setAVTarget(currentTextureAVTarget{origin: node.origin, occurrence: node.occurrence})
	return nil
}
func (a *currentControllerBank) targetSingleTexture(single *currentSingleController, owner, object int) error {
	if single == nil || single.texture == nil {
		return nil
	}
	return a.targetTextureController(single.texture, owner, object)
}

func (a *currentControllerBank) textureController(id int32) (*currentTextureController, KFController, error) {
	if made, ok := a.created[int(id)]; ok {
		if made.kind != "NiTextureTransformController" || made.single == nil || made.single.texture == nil {
			return nil, KFController{}, errors.New("CURRENT Texture candidate lost its suffix")
		}
		return made.single.texture, made.single.clock, nil
	}
	if a.origin.physicalSource {
		ref, err := a.origin.ControllerReference(int(id))
		if err != nil {
			return nil, KFController{}, err
		}
		c := ref.controller
		if c == nil || c.life.terminal || c.texture == nil {
			return nil, KFController{}, unsupportedCurrent("CURRENT physical Texture lacks its live typed suffix")
		}
		return c.texture, c.clock, nil
	}
	p := a.origin.controls
	records := a.origin.rig.geometry.Walk.Records
	if p == nil || id < 0 || int(id) >= len(records) {
		return nil, KFController{}, errors.New("CURRENT Texture lacks its physical controller owner")
	}
	record := &records[id]
	if !isCurrentTextureController(record) || record.Clock == nil || record.TextureMotion == nil {
		return nil, KFController{}, unsupportedCurrent("CURRENT Texture requires its loaded NIF selector/clock")
	}
	clock, err := loadCurrentTextureClock(*record.Clock, record.Animation.Version)
	if err != nil {
		return nil, clock, err
	}
	c := p.textureControllers[id]
	if c == nil {
		v := record.TextureMotion
		c = &currentTextureController{shader: v.ShaderMap, slot: uint16(v.Slot), operation: v.Member}
		if property := a.textureProperty(int(clock.Target)); property != nil {
			c.setTarget(property)
		} else if clock.Target >= 0 {
			object, err := a.origin.RecordObject(int(clock.Target))
			if err != nil {
				return nil, clock, err
			}
			if err = a.targetTextureController(c, int(clock.Target), object); err != nil {
				return nil, clock, err
			}
		}
		if p.textureControllers == nil {
			p.textureControllers = make(map[int32]*currentTextureController)
		}
		p.textureControllers[id] = c
	}
	return c, clock, nil
}

func (a *currentActorManager) bindTextureTarget(sequence *currentActorSequence, target int, track *trackBinding) (bool, error) {
	i := a.origin
	owner := i.tree.nodes[target].source
	if track.propertyKind != "" {
		if property := i.rig.localProperty(owner, track.propertyKind); property >= 0 {
			owner = int(property)
		}
	}
	chain, err := a.controllerChain(owner)
	if err != nil {
		return false, err
	}
	var producer *currentManagedController
	for _, id := range chain {
		if a.controllerKind(id) != "NiTextureTransformController" || a.removed[int(id)] {
			continue
		}
		suffix, _, err := a.textureController(id)
		if err != nil {
			return false, err
		}
		descriptor, err := currentTextureControllerDescriptor(suffix.shader, suffix.slot, suffix.operation)
		if err != nil {
			return false, err
		}
		if descriptor != track.controllerID {
			continue
		}
		producer = a.controllers[int(id)]
		if producer == nil {
			producer = &currentManagedController{source: int(id), bank: a.currentControllerBank}
		}
		break
	}
	made := false
	if producer == nil {
		producer, err = a.restoreControllerTarget(sequence, track, owner, target, track)
		if err != nil {
			return false, err
		}
		made = producer != nil
	}
	if producer == nil {
		if track.sourceController < 0 {
			return false, a.bindMissingSequenceCandidate(sequence, track)
		}
		producer, made, err = a.bindSerializedSingle(sequence, owner, target, track)
		if err != nil {
			return made, err
		}
	}
	a.controllers[producer.source] = producer
	if err = a.admitManagedSingle(int32(producer.source)); err != nil {
		return made, err
	}
	a.bindSourceTarget(sequence, producer, 0, target, track, track)
	delete(i.controllerIssues, int32(producer.source))
	return made, nil
}

func (a *currentControllerBank) sampleManagedTexture(id int32, producer *currentManagedController, caller float32) error {
	if producer != nil && producer.physical != nil {
		if producer.physical.life.snapshot {
			return a.sampleSnapshotManagedTexture(producer, caller)
		}
		return a.samplePhysicalManagedTexture(producer, caller)
	}
	suffix, clock, err := a.textureController(id)
	if err != nil {
		return err
	}
	state, err := a.managedSingleState(id)
	if err != nil {
		return err
	}
	clock.Flags |= 0x20
	sample := func(at float32) (float32, bool, error) {
		if len(producer.targets) != 1 || producer.targets[0].blend == nil {
			return 0, false, errors.New("managed Texture lacks its physical Float blend")
		}
		return producer.targets[0].blend.sampleFloat(at, a.actor.sampleInputFloat)
	}
	return suffix.update(state, clock, caller, nil, sample, nil)
}
