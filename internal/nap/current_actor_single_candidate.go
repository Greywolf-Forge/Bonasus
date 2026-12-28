// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"strings"
)

type currentKFControllerIdentity struct {
	file   *KFFile
	record int32
}

type currentSingleController struct {
	clock       KFController
	state       inlineState
	inputReady  bool
	colorTarget uint16
	texture     *currentTextureController
}

func prepareCurrentSingleCandidate(file *KFFile, record int32, kind string) (*currentSingleController, error) {
	if file == nil || record < 0 || int(record) >= len(file.Records) {
		return nil, errors.New("invalid serialized CURRENT controller candidate")
	}
	source := file.Records[record]
	if source.Type != kind || (kind != "NiAlphaController" && kind != "NiVisController" && kind != "NiMaterialColorController" && kind != "NiTextureTransformController") {
		return nil, unsupportedCurrent("serialized KF controller candidate %s requires its typed Load/Link", source.Type)
	}

	legacyVis := kind == "NiVisController" && file.legacyNamedSequence()
	legacyColor := kind == "NiMaterialColorController" && file.legacyNamedSequence()
	legacyTexture := kind == "NiTextureTransformController" && file.legacyNamedSequence()
	texture := kind == "NiTextureTransformController" && (legacyTexture || file.VersionCode >= 0x0a010068)
	if (file.VersionCode < 0x0a010072 && !legacyVis && !legacyColor && !texture) || (kind == "NiMaterialColorController" && !legacyColor) {
		return nil, unsupportedCurrent("serialized KF controller candidate requires its older Load/Link")
	}
	if source.Controller == nil {
		return nil, errors.New("serialized CURRENT controller candidate lacks its clock")
	}
	clock := *source.Controller
	if clock.Next < -1 || clock.Target < -1 || clock.Interpolator < -1 || int(clock.Next) >= len(file.Records) || int(clock.Target) >= len(file.Records) || int(clock.Interpolator) >= len(file.Records) {
		return nil, errors.New("invalid serialized CURRENT candidate links")
	}
	if clock.Next != -1 || clock.Target != -1 {
		return nil, unsupportedCurrent("serialized KF controller candidate requires its linked source owner/Next")
	}
	if (legacyVis || legacyColor || legacyTexture) && (clock.Interpolator != -1 || clock.Data < -1 || int(clock.Data) >= len(file.Records)) {
		return nil, errors.New("invalid legacy CURRENT single Data/input link")
	}

	if texture {
		if source.Control == nil {
			return nil, errors.New("Texture candidate lacks its loaded selector")
		}
		loaded, err := loadCurrentTextureClock(clock, file.VersionCode)
		if err != nil {
			return nil, err
		}
		suffix := &currentTextureController{shader: source.Control.ShaderMap, slot: uint16(source.Control.TextureSlot), operation: source.Control.Operation}
		return &currentSingleController{clock: loaded, state: newInlineState(loaded), texture: suffix}, nil
	}
	if legacyColor {
		if source.Control == nil {
			return nil, errors.New("legacy MaterialColor candidate lacks its selector")
		}
		loaded, selector, err := loadCurrentMaterialColor(clock, file.VersionCode, source.Control.ColorTarget)
		if err != nil {
			return nil, err
		}
		return &currentSingleController{clock: loaded, state: newInlineState(loaded), colorTarget: selector}, nil
	}
	loaded, err := currentControllerLoadFlags(file.VersionCode, clock.Flags, 0x80, nil)
	if err != nil {
		return nil, err
	}
	clock.Flags = loaded.flags
	return &currentSingleController{clock: clock, state: newInlineState(clock)}, nil
}

func (a *currentActorManager) bindSerializedSingle(sequence *currentActorSequence, owner, object int, track *trackBinding) (*currentManagedController, bool, error) {
	if track.sourceController < 0 {
		return nil, false, errors.New("serialized candidate path received NULL")
	}
	key := currentKFControllerIdentity{file: sequence.clip.source, record: track.sourceController}
	retained, err := a.candidateController(key)
	if err != nil {
		return nil, false, err
	}
	if retained != nil {
		if retained.bank != a.currentControllerBank {
			retained, err = a.retargetController(retained, owner, object, track)
			if err != nil {
				return nil, false, err
			}
		}
		producer, id := retained, retained.source
		made, exists := a.created[id]
		if producer == nil || !exists || made.single == nil {
			return nil, false, errors.New("serialized CURRENT candidate lost its physical controller")
		}
		if made.owner != owner {
			chain, err := a.controllerChain(owner)
			if err != nil {
				return nil, false, err
			}

			a.detachController(made.owner, int32(id))
			a.chains[owner] = append([]int32{int32(id)}, chain...)
			made.owner = owner
			if err = a.targetSingleTexture(made.single, owner, object); err != nil {
				return nil, true, err
			}
			a.created[id] = made
			delete(a.removed, id)
			if len(producer.targets) != 0 {
				producer.targets[0].object = object
			}
		}
		return producer, true, nil
	}
	single, err := prepareCurrentSingleCandidate(key.file, key.record, track.controllerKind)
	if err != nil {
		return nil, false, err
	}
	producer, err := a.createController(owner, track.controllerKind)
	if err != nil {
		return nil, false, err
	}
	made := a.created[producer.source]
	made.single = single
	if err = a.targetSingleTexture(single, owner, object); err != nil {
		return nil, true, err
	}
	a.created[producer.source] = made
	if a.candidates == nil {
		a.candidates = make(map[currentKFControllerIdentity]int)
	}
	a.candidates[key] = producer.source

	if id := single.clock.Interpolator; id >= 0 {
		initial := key.file.Records[id]
		if initial.Blend != nil || strings.HasPrefix(initial.Type, "NiBlend") {
			return nil, true, unsupportedCurrent("serialized KF controller candidate requires its retained loaded blend")
		}
	}
	producer.targets = []currentManagedTarget{{object: object, blend: newCurrentBlend(2)}}
	single.inputReady = true
	single.clock.Flags |= 0x20
	return producer, true, nil
}

func (a *currentControllerBank) cloneSingleCandidates(source *currentControllerBank, owners ...map[*CurrentImport]*CurrentImport) {
	a.candidates = make(map[currentKFControllerIdentity]int, len(source.candidates))
	for key, id := range source.candidates {
		a.candidates[key] = id
	}
	var rebaseTexture func(*currentTextureController) *currentTextureController
	for id, controller := range a.created {
		if controller.single != nil {
			copy := *controller.single
			if copy.texture != nil {
				if rebaseTexture == nil {
					var targetPose, sourcePose *Pose
					if a.origin != nil && a.origin.controls != nil {
						targetPose = a.origin.controls.Pose
					}
					if source.origin != nil && source.origin.controls != nil {
						sourcePose = source.origin.controls.Pose
					}
					rebaseTexture = currentTextureSnapshotRebaser(targetPose, sourcePose, owners...)
				}
				copy.texture = rebaseTexture(copy.texture)
			}
			controller.single = &copy
			a.created[id] = controller
		}
	}
}

func (a *currentControllerBank) managedSingleState(id int32) (*inlineState, error) {
	if producer := a.controllers[int(id)]; producer != nil && producer.physical != nil {
		c := producer.physical
		if c.life.terminal || c.state == nil || c.clock.Flags&0x20 == 0 {
			return nil, unsupportedCurrent("physical Single visit lacks its live managed clock")
		}
		return c.state, nil
	}
	if made, ok := a.created[int(id)]; ok {
		if made.single == nil {
			return nil, errors.New("CURRENT single controller lost its retained clock")
		}
		return &made.single.state, nil
	}
	if a.origin.controls == nil {
		return nil, errors.New("managed CURRENT controller lacks its clock owner")
	}
	return a.origin.controls.loadedManagedState(id)
}

func (p *InlinePlayback) loadedManagedState(id int32) (*inlineState, error) {
	if p == nil || p.source == nil || p.source.rig == nil {
		return nil, errors.New("managed CURRENT clock has no source owner")
	}
	for index, channel := range p.source.channels {
		if channel.controller == id {
			return &p.states[index], nil
		}
	}
	if state := p.managedStates[id]; state != nil {
		return state, nil
	}
	records := p.source.rig.geometry.Walk.Records
	if id < 0 || int(id) >= len(records) || records[id].Clock == nil {
		return nil, errors.New("managed CURRENT controller has no loaded clock")
	}
	clock := records[id].Clock

	initial := newInlineState(*clock)
	state := &initial
	if p.managedStates == nil {
		p.managedStates = make(map[int32]*inlineState)
	}
	p.managedStates[id] = state
	return state, nil
}

func (a *currentControllerBank) singleOwner(id int32) (int, error) {
	if made, ok := a.created[int(id)]; ok {
		return made.owner, nil
	}
	records := a.origin.rig.geometry.Walk.Records
	if id < 0 || int(id) >= len(records) || records[id].Clock == nil {
		return -1, errors.New("managed CURRENT controller lost its target")
	}
	return int(records[id].Clock.Target), nil
}

func (a *currentControllerBank) singleAVTarget(id int32, producer *currentManagedController) (*plotCurrentAV, error) {
	if c := producer.physical; c != nil {
		if c.target == nil || c.propertyTarget != nil || c.target.effectLifetime == nil || c.target.effectLifetime.terminal {
			return nil, unsupportedCurrent("physical Single reached its NULL, property or retired AV target")
		}
		return c.target, nil
	}
	owner, err := a.singleOwner(id)
	if err != nil {
		return nil, err
	}
	if len(producer.targets) != 1 {
		return nil, errors.New("managed CURRENT single has no unique target")
	}
	object := producer.targets[0].object
	if !a.origin.tree.valid(object) {
		return nil, unsupportedCurrent("managed CURRENT single reached its null target")
	}
	node := a.origin.tree.nodes[object]
	if node.origin != a.origin || node.source != owner {
		return nil, unsupportedCurrent("managed CURRENT single requires its physical target layout")
	}
	return node, nil
}

func (a *currentControllerBank) admitManagedSingle(id int32) error {
	if _, err := a.managedSingleState(id); err != nil {
		return err
	}
	if made, ok := a.created[int(id)]; ok {
		if made.single != nil && !made.single.inputReady {
			return unsupportedCurrent("serialized KF controller candidate requires its retained loaded blend")
		}
		return nil
	}
	producer := a.controllers[int(id)]
	if producer != nil && len(producer.targets) != 0 && producer.targets[0].blend != nil {
		return nil
	}
	records := a.origin.rig.geometry.Walk.Records
	input := records[id].Clock.Interpolator
	if input >= 0 && int(input) < len(records) && strings.HasPrefix(records[input].Type, "NiBlend") {
		return unsupportedCurrent("managed CURRENT single requires its retained loaded blend")
	}
	return nil
}
