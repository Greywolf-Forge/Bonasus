// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

type currentManagedTarget struct {
	object int
	track  *trackBinding
	blend  *currentBlend
}
type currentManagedController struct {
	physical *currentTimeController
	source   int
	bank     *currentControllerBank
	multi    bool
	targets  []currentManagedTarget
}

type CurrentActor struct {
	physicalActor                  bool
	strongReferences               uint32
	lastRelease, allocationRetired bool
	physicalKFM                    CurrentKFMSlot
	physicalCtorPhase              uint8
	physicalKFMOrigin              *CurrentImport
	physicalBody                   CurrentAVSlot
	physicalManager                CurrentControllerSlot
	physicalReference              CurrentControllerSlot
	terminal, retired              bool
	terminalPhase                  uint8
	physicalConstruction           uint8
	sequenceOperationObserver      func(CurrentSequenceOperation)
	selectStores                   *currentActorSelectStores
	physicalRebind                 *currentPhysicalActorRebind
	currentActorSequence
	*currentActorManager
	reference                                                    currentActorReference
	bools                                                        currentKFBools
	floats                                                       currentKFFloats
	points                                                       currentKFPoints
	transforms                                                   currentKFTransforms
	transformData                                                currentTransformDataBank
	transformXYZ                                                 currentXYZBank
	compacts                                                     currentCompactBank
	morphFiles                                                   map[*KFFile]*currentKFMorphFile
	lookAts                                                      currentKFLookAts
	effects                                                      CurrentActorEffects
	loaded                                                       currentLoadedSequences
	definition                                                   *KFMManager
	autoActivate                                                 bool
	current, desired, pending                                    uint16
	actorPhase                                                   uint32
	actorNow, transitionStart, transitionEnd                     float32
	transitionSourceTime, transitionDuration                     float32
	transitionKind                                               uint32
	transitionMarker                                             string
	transitionSourceMarker                                       string
	transitionPairs                                              [][2]string
	transitionMarkerPresent, deferred, callbacksDirty, advancing bool
	lastCallbackDue                                              float32
	registrations                                                []*currentEventRegistration
	nextRegistration                                             uint64
	events                                                       []CurrentAnimationEvent
	chainActive                                                  bool
	chainAt                                                      float32
	chainIDs                                                     []uint16
	chainWaits                                                   []float32
	additionalSequences                                          []uint16
}

func (i *CurrentImport) BindClip(clip *Clip) (*CurrentActor, error) {
	return i.BindClipAt(i.root, clip)
}
func (i *CurrentImport) BindClipAt(root int, clip *Clip) (*CurrentActor, error) {
	if i != nil && i.physicalSource {
		return nil, unsupportedCurrent("physical SOURCE Actor requires owning KF adoption through BindKFM")
	}
	if clip == nil {
		return nil, nil
	}
	if clip.rig != i.rig {
		return nil, errors.New("CURRENT actor has a foreign source rig")
	}
	actor, err := i.newCurrentActor(root, i.rig.geometry.Walk.Records[clip.master].Name)
	if err != nil {
		return nil, err
	}
	if err = actor.LoadSequence(0, clip); err != nil {
		return nil, err
	}
	actor.autoActivate = true
	i.actor, i.managed = actor, actor.currentControllerBank
	i.tree.actors = append(i.tree.actors, actor)
	return actor, nil
}

func (i *CurrentImport) newCurrentActor(root int, masterName string) (*CurrentActor, error) {
	if i.runtime != nil && !i.physicalSource {
		return nil, unsupportedCurrent("managed actor requires joined physical controller runtime")
	}
	if i.actor != nil {
		return nil, errors.New("CURRENT import already owns an actor")
	}
	master := i.tree.Find(root, masterName)
	if master < 0 || i.tree.nodes[master].origin != i {
		return nil, errors.New("CURRENT actor master is absent from its reached tree")
	}
	if i.physicalSource {
		if err := validatePhysicalActorBody(i, root, master); err != nil {
			return nil, err
		}
	}
	a := newCurrentActorState()
	a.currentActorManager = a.newCurrentManager(i, root, master)
	return a, nil
}

func newCurrentActorState() *CurrentActor {
	return &CurrentActor{current: CurrentNoSequence, desired: CurrentNoSequence, pending: CurrentNoSequence, actorNow: currentSequenceUnset, lastCallbackDue: math.MaxFloat32, chainAt: currentSequenceUnset}
}

func (actor *currentActorManager) bindSequence(sequence *currentActorSequence) error {
	if sequence.physical != nil {
		return actor.bindPhysicalSequence(sequence)
	}
	i, clip, master := actor.origin, sequence.clip, actor.master
	if i.physicalSource {
		return unsupportedCurrent("managed CURRENT physical SOURCE requires its owning KF/controlled-block receiver")
	}
	if clip == nil || clip.rig == nil {
		return errors.New("CURRENT actor has a foreign source rig")
	}
	if len(clip.emitters) != 0 {
		return unsupportedCurrent("managed actor emitter inputs require PSys runtime")
	}
	if clip.hasMorph {
		if _, err := actor.actor.prepareKFMorphFile(clip.source); err != nil {
			return err
		}
	}
	records := i.rig.geometry.Walk.Records
	if i.tree.Find(master, clip.rig.geometry.Walk.Records[clip.master].Name) != master {
		return errors.New("CURRENT sequence has a different physical master")
	}
	masterRecord := i.tree.nodes[master].source
	masterChain, err := actor.controllerChain(masterRecord)
	if err != nil {
		return err
	}
	var multi *currentManagedController
	for _, id := range masterChain {
		if actor.controllerKind(id) == "NiMultiTargetTransformController" {
			if existing := actor.controllers[int(id)]; existing != nil {
				multi = existing
				break
			}
			multi = &currentManagedController{source: int(id), bank: actor.currentControllerBank, multi: true}
			for _, ref := range records[id].References {
				if strings.HasPrefix(ref.Role, "extra-target[") {
					if ref.Value < -1 {
						return fmt.Errorf("managed CURRENT Multi has invalid target reference %d", ref.Value)
					}
					object := -1
					if ref.Value >= 0 {
						object, err = i.RecordObject(int(ref.Value))
						if err != nil {
							return err
						}
					}
					multi.targets = append(multi.targets, currentManagedTarget{object: object})
				}
			}
			actor.controllers[int(id)] = multi
			break
		}
	}
	created := false
	if multi == nil {
		count := 0
		for _, names := range clip.blockNames {
			if strings.EqualFold(names[2], "NiTransformController") {
				count++
			}
		}
		if count > math.MaxUint16 {
			return unsupportedCurrent("managed CURRENT Multi capacity %d exceeds its source ushort", count)
		}
		if count != 0 {
			multi, err = actor.createController(masterRecord, "NiMultiTargetTransformController")
			if err != nil {
				return err
			}
			multi.multi = true
			multi.targets = make([]currentManagedTarget, count)
			for slot := range multi.targets {
				multi.targets[slot].object = -1
			}
			created = true
		}
	}

	multiBindings, err := actor.bindMultiTargets(clip, multi)
	if err != nil {
		return err
	}

	for _, names := range clip.blockNames {
		if names[1] == "" || names[2] == "NiAlphaController" || names[2] == "NiMaterialColorController" || names[2] == "NiTextureTransformController" {
			continue
		}
		target := i.tree.Find(master, names[0])
		if target < 0 {
			continue
		}
		node := i.tree.nodes[target]
		if node.origin != i || node.replaced {
			return errors.New("managed CURRENT property palette crossed an import")
		}
		if i.rig.localProperty(node.source, names[1]) < 0 {
			return unsupportedCurrent("managed CURRENT found target %q lacks local %s", names[0], names[1])
		}
	}
	for index := range clip.bindings {
		track := &clip.bindings[index]
		if err := actor.actor.bindInputCompact(track); err != nil {
			return err
		}
		if err := actor.actor.bindInputTransform(track); err != nil {
			return err
		}
		if err := actor.actor.bools.bind(track); err != nil {
			return err
		}
		if err := actor.actor.floats.bind(track); err != nil {
			return err
		}
		if err := actor.actor.points.bind(track); err != nil {
			return err
		}
		inputBound, err := actor.actor.bindInputLookAtAt(track, actor.origin, actor.master)
		if err != nil {
			return err
		}
		if binding, ok := multiBindings[index]; ok {

			actor.retainSequenceBinding(sequence, binding)
			continue
		}
		if !inputBound {
			continue
		}

		target, err := actor.trackTarget(clip, track)
		if err != nil {
			return err
		}
		if target < 0 {
			continue
		}
		if i.tree.nodes[target].origin != i || i.tree.nodes[target].replaced {
			return errors.New("managed CURRENT palette crossed an import")
		}
		if track.morphName != nil {
			made, err := actor.bindMorphTarget(sequence, target, track)
			if err != nil {
				return err
			}
			created = created || made
			continue
		}
		if track.propertyKind == "" && (track.controllerKind == "NiLightDimmerController" || track.controllerKind == "NiLightColorController") {
			made, err := actor.bindLightTarget(sequence, target, track)
			if err != nil {
				return err
			}
			created = created || made
			continue
		}
		if track.controllerKind == "NiMaterialColorController" && track.color != nil {
			made, err := actor.bindMaterialColorTarget(sequence, target, track)
			if err != nil {
				return err
			}
			created = created || made
			continue
		}
		if track.controllerKind == "NiAlphaController" && track.scalar != nil && track.color == nil && track.uv == nil && track.controllerID == "" {
			made, err := actor.bindAlphaTarget(sequence, target, track)
			if err != nil {
				return err
			}
			created = created || made
			continue
		}
		if track.controllerKind == "NiTextureTransformController" && track.scalar != nil {
			made, err := actor.bindTextureTarget(sequence, target, track)
			if err != nil {
				return err
			}
			created = created || made
			continue
		}

		if track.propertyKind != "" || track.scalar != nil || track.color != nil || track.uv != nil {
			return unsupportedCurrent("managed CURRENT property %s on object #%d requires a live property producer", track.propertyKind, track.node)
		}
		if track.controllerKind != "NiTransformController" && track.controllerKind != "NiVisController" {
			return unsupportedCurrent("managed CURRENT controller %q on object #%d is unbound", track.controllerKind, track.node)
		}
		if track.controllerID != "" {
			return unsupportedCurrent("managed CURRENT controller ID %q on object #%d is unbound", track.controllerID, track.node)
		}
		targetChain, err := actor.controllerChain(i.tree.nodes[target].source)
		if err != nil {
			return err
		}
		bound := false
		for _, id := range targetChain {
			if actor.controllerKind(id) == track.controllerKind && !actor.removed[int(id)] {
				producer := actor.controllers[int(id)]
				if producer == nil {
					producer = &currentManagedController{source: int(id), bank: actor.currentControllerBank}
					actor.controllers[int(id)] = producer
				}
				if track.controllerKind == "NiVisController" {
					if err := actor.admitManagedSingle(id); err != nil {
						return err
					}
					delete(i.controllerIssues, id)
				}
				actor.bindTarget(sequence, producer, 0, target, track)
				bound = true
				break
			}
		}
		if !bound {
			producer, err := actor.restoreControllerTarget(sequence, track, i.tree.nodes[target].source, target, track)
			if err != nil {
				return err
			}
			if producer != nil {
				if track.controllerKind == "NiVisController" {
					if err := actor.admitManagedSingle(int32(producer.source)); err != nil {
						return err
					}
				}
				actor.bindTarget(sequence, producer, 0, target, track)
				bound, created = true, true
			}
		}
		if !bound && track.controllerKind == "NiVisController" && track.sourceController >= 0 {
			producer, made, err := actor.bindSerializedSingle(sequence, i.tree.nodes[target].source, target, track)
			if err != nil {
				return err
			}
			created = created || made
			if err := actor.admitManagedSingle(int32(producer.source)); err != nil {
				return err
			}
			actor.bindTarget(sequence, producer, 0, target, track)
			bound = true
		}
		if !bound {
			if err := actor.bindMissingSequenceCandidate(sequence, track); err != nil {
				return err
			}
		}
	}
	if created {
		if err := actor.recalculateSelective(master); err != nil {
			return err
		}
	}
	return nil
}

func (a *CurrentActor) Publish(seconds float64) error {
	if a != nil && a.terminal {
		return unsupportedCurrent("terminal Actor cannot execute Publish")
	}
	if err := a.requirePhysicalKFMBody(); err != nil {
		return err
	}
	now := float32(seconds)
	if !finite32(now) {
		return errors.New("invalid managed CURRENT caller time")
	}
	if a.autoActivate && !a.time.live {
		if _, err := a.ActivateSequence(a.id, CurrentActivation{ResetTime: true, Weight: 1}); err != nil {
			return err
		}
	}
	if a.currentActorManager != nil && a.currentActorManager.physical != nil {
		return a.currentActorManager.publishPhysical(now)
	}
	for _, sequence := range a.sequences {
		if sequence == nil {
			continue
		}
		if err := a.publishSequence(sequence, now, true); err != nil {
			return err
		}
	}
	return nil
}

func (a *CurrentActor) sampleOwner(record int) error {
	object := -1
	if ids := a.origin.records[record]; len(ids) == 1 {
		object = ids[0]
	}
	return a.origin.sampleCurrentOwner(record, object, 0)
}

func (a *CurrentActor) sampleController(id int32) (bool, error) { return a.sampleControllerAt(id, 0) }

func (b *currentControllerBank) sampleControllerAt(id int32, caller float32) (bool, error) {
	if made, ok := b.created[int(id)]; ok && made.kind == "NiControllerManager" {
		if made.physical == nil || made.physical.manager == nil {
			return true, unsupportedCurrent("manager visit has no physical typed body")
		}
		return true, made.physical.manager.publishPhysical(caller)
	}
	if b.origin != nil && b.origin.physicalSource && id >= 0 && int(id) < len(b.origin.rig.geometry.Walk.Records) &&
		b.origin.rig.geometry.Walk.Records[id].Type == "NiControllerManager" {
		ref, err := b.origin.ControllerReference(int(id))
		if err != nil {
			return true, err
		}
		if ref.controller == nil || ref.controller.manager == nil {
			return true, unsupportedCurrent("SOURCE manager visit lacks its physical receiver")
		}
		return true, ref.controller.manager.publishPhysical(caller)
	}
	a := b.actor
	if b.removed[int(id)] {
		return true, nil
	}
	controller := b.controllers[int(id)]
	if controller == nil {
		return false, nil
	}
	if controller.physical != nil && b.controllerKind(id) == "NiPSysEmitterCtlr" {

		return false, nil
	}
	if b.controllerKind(id) == "NiGeomMorpherController" {
		return true, b.sampleManagedMorph(id, caller)
	}
	if kind := b.controllerKind(id); kind == "NiAlphaController" || kind == "NiVisController" ||
		kind == "NiTransformController" && controller.physical != nil {
		if controller.physical != nil && controller.physical.life.snapshot {
			return true, b.sampleSnapshotManagedSingle(id, controller)
		}
		return true, b.sampleManagedSingle(id, controller)
	}
	if b.controllerKind(id) == "NiFloatExtraDataController" {
		return true, b.samplePhysicalManagedFloatExtra(controller, caller)
	}
	if b.controllerKind(id) == "NiTextureTransformController" {
		return true, b.sampleManagedTexture(id, controller, caller)
	}
	if b.controllerKind(id) == "NiMaterialColorController" {
		if controller.physical != nil {
			return true, b.samplePhysicalManagedMaterialColor(controller, caller)
		}
		return true, b.sampleManagedMaterialColor(id, controller)
	}
	if kind := b.controllerKind(id); kind == "NiLightDimmerController" || kind == "NiLightColorController" {
		if kind == "NiLightColorController" && controller.physical != nil {
			return true, b.samplePhysicalManagedLightColor(controller, caller)
		}
		if kind == "NiLightDimmerController" && controller.physical != nil {
			return true, b.samplePhysicalManagedLightDimmer(controller, caller)
		}
		return true, b.sampleManagedLight(id, controller)
	}

	multiOut := currentLegacyUnsetTransform()
	for index, target := range controller.targets {
		if controller.multi && target.blend != nil {
			resolve := func() *plotCurrentAV {
				id := controller.targets[index].object
				if id < 0 || !b.origin.tree.valid(id) {
					return nil
				}
				return b.origin.tree.nodes[id]
			}
			if err := sampleCurrentMultiBlend(target.blend, resolve, caller, &multiOut,
				func(input *trackBinding, at float32, owner *plotCurrentAV, out *KFTransform) (bool, error) {
					return b.sampleSequenceTransformInto(input, at, target.object, owner, out)
				}); err != nil {
				return true, err
			}
			continue
		}
		if target.object < 0 || target.track == nil {
			continue
		}
		track := target.track
		if target.blend == nil {
			if a == nil || !a.active {
				continue
			}
			node := b.origin.tree.nodes[target.object]
			if controller.multi && node.flags&2 == 0 {
				continue
			}
			value := PoseNode{Local: rawPlotTransform(node.local), Hidden: node.flags&1 != 0}
			visibility, err := track.sampleNode(&value, a.input)
			if err != nil {
				return true, err
			}
			node.local = cityTRS(&value.Local)
			if visibility {
				node.flags &^= 1
				if value.Hidden {
					node.flags |= 1
				}
			}
			continue
		}
		blend := target.blend
		if track.scalar != nil {
			value, valid, err := blend.sampleFloat(caller, b.sampleSequenceFloat)
			if err != nil {
				return true, err
			}
			if valid {
				if track.uv != nil {
					err = track.uv.apply(b.origin.controls.Pose, value)
				} else if track.propertyKind == "NiMaterialProperty" {
					err = b.origin.controls.writeCurrentMaterialAlpha(track.material, value)
				} else {
					return true, unsupportedCurrent("managed CURRENT Float target %s", track.controllerKind)
				}
				if err != nil {
					return true, err
				}
			}
			continue
		}
		node := b.origin.tree.nodes[target.object]
		if track.controllerKind == "NiVisController" {
			value, valid, err := blend.sampleBool(caller, b.sampleSequenceBool)
			if err != nil {
				return true, err
			}
			if valid {
				node.flags &^= 1
				if value == 0 {
					node.flags |= 1
				}
			}
			continue
		}
		if controller.multi && node.flags&2 == 0 {
			continue
		}
		raw, valid, err := blend.sampleTransform(caller, func(input *trackBinding, at float32) (KFTransform, bool, error) {
			return b.sampleSequenceTransform(input, at, target.object)
		})
		if err != nil {
			return true, err
		}
		if valid {
			value := PoseNode{Local: rawPlotTransform(node.local)}
			if err := applyRawTransform(&value, raw); err != nil {
				return true, err
			}
			node.local = cityTRS(&value.Local)
		}
	}
	return true, nil
}

func (b *trackBinding) writesScale() bool {
	return b.pose != nil && b.pose.Scale != -math.MaxFloat32 || b.curve != nil && len(b.curve.Scale.Keys) != 0 || b.spline != nil && len(b.spline.channels[2]) != 0
}

func (s *CurrentTree) PublishActors(seconds float64) error {
	for _, actor := range s.actors {
		if actor.currentActorManager != nil && actor.currentActorManager.physical != nil {
			continue
		}
		if err := actor.Publish(seconds); err != nil {
			return err
		}
	}
	return nil
}

func (s *PlotMetadata) FinishCurrentActors() (string, error) {
	if !s.validMetadataTree() || s.phase != plotContoursDone {
		return "", errors.New("Plot actor phase requires completed contours")
	}
	if err := s.PublishActors(0); err != nil {
		return "", err
	}
	if err := s.Update(s.root, CurrentUpdate{VisitHidden: true, Controllers: true}); err != nil {
		return "", err
	}
	if err := s.RefreshLightScopes(s.root); err != nil {
		return "", err
	}
	s.bounds.Full = s.nodes[s.root].bound
	s.phase = plotActorDone
	return "", nil
}
