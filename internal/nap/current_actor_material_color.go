// SPDX-License-Identifier: MIT
package nap

import "errors"

func currentMaterialColorDescriptor(selector uint16) string {
	switch selector & 7 {
	case 0:
		return "AMB"
	case 1:
		return "DIFF"
	case 2:
		return "SPEC"
	case 3:
		return "SELF_ILLUM"
	}
	return ""
}
func currentLegacyKFMaterialColorInput(id currentKFInputIdentity) (*currentPoint3Source, error) {
	if id.file == nil || !id.file.legacyNamedSequence() || !id.constructed || id.record < 0 || int(id.record) >= len(id.file.Records) {
		return nil, errors.New("legacy MaterialColor lacks its physical head identity")
	}
	head := &id.file.Records[id.record]
	clock := head.Controller
	if head.Type != "NiMaterialColorController" || clock == nil || clock.Interpolator != -1 || clock.Data < -1 || int(clock.Data) >= len(id.file.Records) {
		return nil, errors.New("legacy MaterialColor has invalid physical Data/input")
	}
	var data *KFRecord
	if clock.Data >= 0 {
		data = &id.file.Records[clock.Data]
	}
	return currentLegacyMaterialColorInput(id.record, data)
}

func (a *currentControllerBank) materialColorSelector(id int32) (uint16, error) {
	if producer := a.controllers[int(id)]; producer != nil && producer.physical != nil {
		if producer.physical.life.kind != "NiMaterialColorController" {
			return 0, errors.New("CURRENT MaterialColor lost its actual typed controller")
		}
		return producer.physical.colorTarget, nil
	}
	if made, ok := a.created[int(id)]; ok {
		if made.kind != "NiMaterialColorController" || made.single == nil {
			return 0, errors.New("CURRENT MaterialColor lost its controller payload")
		}
		return made.single.colorTarget, nil
	}
	records := a.origin.rig.geometry.Walk.Records
	if id < 0 || int(id) >= len(records) || records[id].Type != "NiMaterialColorController" || records[id].Clock == nil {
		return 0, errors.New("CURRENT MaterialColor has no loaded controller")
	}
	record := &records[id]
	version := a.origin.rig.geometry.Header.VersionCode
	if record.Animation != nil && record.Animation.Version != 0 {
		version = record.Animation.Version
	}
	_, selector, err := loadCurrentMaterialColor(*record.Clock, version, record.ColorTarget)
	return selector, err
}

func (a *currentActorManager) bindMaterialColorTarget(sequence *currentActorSequence, target int, track *trackBinding) (bool, error) {
	i := a.origin
	source := i.tree.nodes[target].source
	property := int32(-1)
	if track.propertyKind != "" {
		property = i.rig.localProperty(source, track.propertyKind)
	}
	owner := source
	if property >= 0 {
		owner = int(property)
	}
	chain, err := a.controllerChain(owner)
	if err != nil {
		return false, err
	}
	var producer *currentManagedController
	for _, id := range chain {
		if a.controllerKind(id) != "NiMaterialColorController" || a.removed[int(id)] {
			continue
		}
		selector, err := a.materialColorSelector(id)
		if err != nil {
			return false, err
		}
		if currentMaterialColorDescriptor(selector) != track.controllerID {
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
	current := *track
	current.material = property
	a.bindSourceTarget(sequence, producer, 0, target, &current, track)
	delete(i.controllerIssues, int32(producer.source))
	return made, nil
}

func (a *currentControllerBank) sampleManagedMaterialColor(id int32, producer *currentManagedController) error {
	state, err := a.managedSingleState(id)
	if err != nil {
		return err
	}
	state.scaled = currentBlendUnset
	if len(producer.targets) != 1 || producer.targets[0].blend == nil {
		return errors.New("managed MaterialColor lacks its physical Point3 blend")
	}
	point, valid, err := producer.targets[0].blend.samplePoint3(state.scaled, func(input *trackBinding, at float32) ([3]float32, bool, error) {
		return a.actor.points.sample(input, at)
	})
	if err != nil || !valid {
		return err
	}
	selector, err := a.materialColorSelector(id)
	if err != nil {
		return err
	}
	if selector&7 > 3 {
		return nil
	}
	owner, err := a.singleOwner(id)
	if err != nil {
		return err
	}
	records := a.origin.rig.geometry.Walk.Records
	if owner < 0 || owner >= len(records) || records[owner].Type != "NiMaterialProperty" {
		return unsupportedCurrent("managed MaterialColor requires its reached physical target layout after Point3/blend")
	}
	if a.origin.controls == nil {
		return errors.New("managed MaterialColor lacks its retained material owner")
	}
	return a.origin.controls.writeCurrentMaterialColor(int32(owner), selector, point)
}
