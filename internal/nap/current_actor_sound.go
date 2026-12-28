// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

type CurrentActorSoundSource struct {
	view  CurrentActorView
	point [3]float32
	event CurrentAnimationEvent
}

func (a *CurrentActor) ObserveSoundBody(event CurrentAnimationEvent) (CurrentAVReference, bool, error) {
	body, _, admitted, err := a.observeSoundBody(event)
	return body, admitted, err
}

func (a *CurrentActor) observeSoundBody(event CurrentAnimationEvent) (CurrentAVReference, CurrentActorView, bool, error) {
	if a == nil || a.physicalCtorPhase != 3 || a.terminal || a.retired || a.physicalRebind != nil || a.physicalBody.pendingRetain {
		return CurrentAVReference{}, CurrentActorView{}, false, errors.New("Plot SOUND lacks its completed physical Actor")
	}
	node := a.physicalBody.node
	if node == nil {
		return CurrentAVReference{}, CurrentActorView{}, false, nil
	}
	if node.record == nil || node.replaced || (!node.effectSnapshot && (node.effectLifetime == nil || node.effectLifetime.terminal || node.effectLifetime.retired)) {
		return CurrentAVReference{}, CurrentActorView{}, false, errors.New("Plot SOUND reached an unavailable physical BODY")
	}
	admitted, err := currentSoundNiAVObject(node.record)
	if err != nil || !admitted {
		return CurrentAVReference{}, CurrentActorView{}, false, err
	}
	if a.currentActorManager == nil || a.currentControllerBank == nil || a.origin == nil || a.origin.tree == nil {
		return CurrentAVReference{}, CurrentActorView{}, false, errors.New("Plot SOUND lacks its current Actor namespace")
	}
	view, err := a.origin.tree.ActorView(a)
	if err != nil {
		return CurrentAVReference{}, CurrentActorView{}, false, err
	}
	if event.Kind != CurrentTextEvent || len(a.events) == 0 {
		return CurrentAVReference{}, CurrentActorView{}, false, errors.New("Plot SOUND is outside its reached TextKey callback")
	}
	pending := a.events[0]
	pending.ActorTime = a.actorNow
	if pending != event {
		return CurrentAVReference{}, CurrentActorView{}, false, errors.New("Plot SOUND changed its reached TextKey head")
	}
	return CurrentAVReference{node: node}, view, true, nil
}

func (a *CurrentActor) ObserveSoundSource(event CurrentAnimationEvent) (CurrentActorSoundSource, bool, error) {
	_, view, admitted, err := a.observeSoundBody(event)
	if err != nil || !admitted {
		return CurrentActorSoundSource{}, false, err
	}
	world, err := a.origin.tree.World(a.body)
	if err != nil {
		return CurrentActorSoundSource{}, false, err
	}
	return CurrentActorSoundSource{view: view, point: world.Translation, event: event}, true, nil
}

func currentSoundNiAVObject(record *NIFRecordRange) (bool, error) {
	switch record.Type {
	case "NiNode", "NiSortAdjustNode", "NiBillboardNode", "NiSwitchNode", "NiLODNode", "FxWidget", "FxButton", "FxRadioButton", "NiCamera", "NiTriShape", "NiTriStrips", "NiPointLight", "NiTextureEffect":
		return true, nil
	case "NiObject", "NiObjectNET":
		return false, nil
	default:
		return false, unsupportedCurrent("Plot SOUND requires qualified %s NiAVObject RTTI", record.Type)
	}
}

func (s CurrentActorSoundSource) Resolve(tree *CurrentTree, event CurrentAnimationEvent) (*CurrentActor, error) {
	if event != s.event || event.Kind != CurrentTextEvent {
		return nil, errors.New("Plot SOUND changed its observed TextKey")
	}
	actor, err := s.view.Resolve(tree)
	if err != nil {
		return nil, err
	}
	node := actor.physicalBody.node
	if node.record == nil || node.replaced || (!node.effectSnapshot && (node.effectLifetime == nil || node.effectLifetime.terminal || node.effectLifetime.retired)) {
		return nil, errors.New("Plot SOUND continuation lost its physical BODY")
	}
	admitted, err := currentSoundNiAVObject(node.record)
	if err != nil {
		return nil, err
	}
	if !admitted {
		return nil, errors.New("Plot SOUND continuation changed BODY RTTI")
	}
	return actor, nil
}

func (s CurrentActorSoundSource) Position() [3]float32 { return s.point }

func (s CurrentActorSoundSource) ValidateFrame(actor *CurrentActor, event CurrentAnimationEvent) error {
	next, admitted, err := actor.ObserveSoundSource(event)
	if err != nil {
		return err
	}
	if !admitted || next.view != s.view || next.event != s.event {
		return errors.New("Plot SOUND continuation changed its Actor/body/event")
	}
	for axis := range s.point {
		if math.Float32bits(next.point[axis]) != math.Float32bits(s.point[axis]) {
			return errors.New("Plot SOUND continuation changed stored BODY World")
		}
	}
	return nil
}
