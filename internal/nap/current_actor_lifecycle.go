// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"slices"
)

const CurrentNoSequence uint16 = 0xfffe

type CurrentActivation struct {
	Priority       int8
	ResetTime      bool
	Weight, EaseIn float32
	Transition     bool
	LinkedSequence *uint16
}

type currentSequenceBinding struct {
	controller, target int
	producer           *currentManagedController
	track              *trackBinding
	source             *trackBinding
	slot               uint8
	unbound            bool
	controllerRetained bool
	zeroFilledID       bool
	caseTransform      bool
	caseAlpha          bool
	miss               currentBindingMiss
}
type currentSequenceAttachment struct {
	controller, target int
	producer           *currentManagedController
	slot               uint8
	track              *trackBinding
	source             *trackBinding
}

type currentSequenceWire struct {
	file     *KFFile
	sequence *KFSequence
}

type currentActorSequence struct {
	wire           currentSequenceWire
	physical       *currentControllerSequence
	physicalSource *CurrentKFSource
	id             uint16
	manager        *currentActorManager
	clip           *Clip
	link           *currentActorSequence
	time           currentSequenceTime
	input          float32
	active         bool
	bindings       []currentSequenceBinding
	attachments    []currentSequenceAttachment
	detaching      bool
	detachIndex    int
}

type CurrentSequenceState struct {
	ID                                                                    uint16
	Name                                                                  string
	Managed                                                               bool
	Bindings                                                              []CurrentSequenceBindingState
	Phase                                                                 uint32
	LinkedSequence                                                        uint16
	Published                                                             bool
	Weight, Offset, Previous, Unwrapped, Mapped, EaseStart, EaseEnd, Held float32
	Attachments                                                           []CurrentSequenceAttachment
}
type CurrentSequenceAttachment struct {
	Controller, TargetSlot int
	InputSlot              uint8
}

func (i *CurrentImport) BindKFM(manager *KFMManager) (*CurrentActor, error) {
	return i.BindKFMAt(i.root, manager)
}
func (i *CurrentImport) BindKFMAt(root int, manager *KFMManager) (*CurrentActor, error) {
	if manager == nil {
		return nil, errors.New("CURRENT actor requires its KFM definition")
	}
	a, err := i.newCurrentActor(root, manager.Master)
	if err != nil {
		return nil, err
	}
	a.definition = manager
	i.actor, i.managed = a, a.currentControllerBank
	i.tree.actors = append(i.tree.actors, a)
	if i.physicalSource {
		if err := a.constructPhysicalActor(); err != nil {
			return a, err
		}
	}
	return a, nil
}

func (a *CurrentActor) sequence(id uint16) *currentActorSequence {
	if a == nil || a.currentActorManager == nil {
		return nil
	}
	for _, s := range a.sequences {
		if s != nil && s.id == id {
			return s
		}
	}
	return nil
}

func (a *CurrentActor) LoadSequence(id uint16, clip *Clip) error {
	if a == nil || clip == nil {
		return errors.New("CURRENT sequence requires an actor and clip")
	}
	if err := a.requirePhysicalKFMBody(); err != nil {
		return err
	}
	if a.origin.physicalSource {
		return unsupportedCurrent("physical SOURCE Actor requires LoadCurrentSequence and its actual owning KF")
	}
	return a.loadClip(id, clip, a.bindSequence)
}

func (a *CurrentActor) loadClip(id uint16, clip *Clip, bind func(*currentActorSequence) error) error {
	if id >= CurrentNoSequence {
		return fmt.Errorf("CURRENT sequence ID %d is a native sentinel", id)
	}
	if existing := a.sequence(id); existing != nil {
		if existing.clip != clip {
			return errors.New("CURRENT loaded sequence cannot be replaced by another source")
		}
		return nil
	}
	if err := a.requireKFMAction(id); err != nil {
		return err
	}
	sequence := &currentActorSequence{id: id, clip: clip}
	if a.currentActorSequence.clip == nil {
		a.currentActorSequence = *sequence
		sequence = &a.currentActorSequence
	}
	accepted, err := a.acceptSequence(id, sequence, bind)
	if err != nil {
		return err
	}
	if !accepted {
		return errors.New("CURRENT new sequence already has a manager")
	}
	return nil
}

func (a *currentActorManager) bindTarget(sequence *currentActorSequence, controller *currentManagedController, index, object int, track *trackBinding) {
	a.bindSourceTarget(sequence, controller, index, object, track, track)
}

func (a *currentActorManager) bindSourceTarget(sequence *currentActorSequence, controller *currentManagedController, index, object int, track, source *trackBinding) {
	binding := a.ensureTarget(controller, index, object, track)
	binding.source = source
	a.retainSequenceBinding(sequence, binding)
}

func (a *currentActorManager) ensureTarget(controller *currentManagedController, index, object int, track *trackBinding) currentSequenceBinding {
	if controller.bank == nil {
		controller.bank = a.currentControllerBank
	}
	if len(controller.targets) == 0 {
		controller.targets = []currentManagedTarget{{object: object}}
	}
	target := &controller.targets[index]
	if target.track == nil {
		target.object, target.track = object, track
	}
	if target.blend == nil {
		target.blend = newCurrentBlend(2)
	}
	return currentSequenceBinding{producer: controller, controller: controller.source, target: index, track: track, source: track, slot: currentBlendNoSlot}
}

func (a *currentActorManager) retainSequenceBinding(sequence *currentActorSequence, next currentSequenceBinding) {
	for bindingIndex := range sequence.bindings {
		binding := &sequence.bindings[bindingIndex]
		original := binding.source
		if original == nil {
			original = binding.track
		}
		if original != next.source {
			continue
		}
		binding.producer = next.producer
		binding.controller, binding.target, binding.unbound = next.controller, next.target, false
		binding.controllerRetained = false
		binding.track, binding.source = next.track, next.source
		for attachmentIndex := range sequence.attachments {
			attachment := &sequence.attachments[attachmentIndex]
			if attachment.source == next.source || attachment.source == nil && attachment.track == original {
				attachment.producer = next.producer
				attachment.controller, attachment.target = next.controller, next.target
				attachment.track, attachment.source = next.track, next.source
			}
		}
		return
	}
	sequence.bindings = append(sequence.bindings, next)
}

func (a *CurrentActor) bindingBlend(controller, target int) (*currentBlend, error) {
	p := a.controllers[controller]
	if p == nil || target < 0 || target >= len(p.targets) || p.targets[target].blend == nil {
		return nil, errors.New("CURRENT sequence lost its physical producer binding")
	}
	return p.targets[target].blend, nil
}

func (a *CurrentActor) ActivateSequence(id uint16, options CurrentActivation) (bool, error) {
	if a != nil && a.terminal {
		return false, unsupportedCurrent("terminal Actor cannot execute ActivateSequence")
	}
	sequence := a.sequence(id)
	if sequence == nil {
		return false, fmt.Errorf("%w %d", ErrAbsentAction, id)
	}
	return a.activateSequence(sequence, options)
}

func (a *CurrentActor) activateSequence(sequence *currentActorSequence, options CurrentActivation) (bool, error) {
	if err := sequence.validatePhysicalExecution(); err != nil {
		return false, err
	}
	if sequence.detaching {
		return false, unsupportedCurrent("CURRENT activation precedes completion of a physical detach")
	}
	sequence.time.construct()
	if sequence.time.phase != 0 {
		return false, nil
	}
	if !finite32(options.Weight) || !finite32(options.EaseIn) {
		return false, errors.New("CURRENT activation has a nonfinite input")
	}
	sequence.link = nil
	if options.LinkedSequence != nil {
		link := a.sequence(*options.LinkedSequence)
		if link == nil {
			return false, fmt.Errorf("%w %d", ErrAbsentAction, *options.LinkedSequence)
		}
		visited := map[*currentActorSequence]bool{}
		for next := link.link; next != nil; next = next.link {
			if next == sequence {
				return false, nil
			}
			if visited[next] {
				return false, unsupportedCurrent("CURRENT activation reaches a cyclic foreign link chain")
			}
			visited[next] = true
		}
		if !currentSequenceMorphCompatible(sequence.textKeys(), link.textKeys()) {
			return false, nil
		}
		sequence.link = link
	}
	if len(sequence.attachments) != 0 {
		return false, errors.New("inactive CURRENT sequence retains an incomplete attachment prefix")
	}
	a.effects.SequenceAttachCalls++
	a.observeSequenceOperation(CurrentSequenceOperation{Kind: CurrentSequenceAttachOperation, Sequence: sequence.id, Priority: options.Priority})
	for index, binding := range sequence.bindings {
		if sequence.bindingUnbound(index) {
			continue
		}
		blend, err := sequence.bindingBlend(a, index)
		if err != nil {
			return false, err
		}
		slot, err := blend.attach(binding.track, 0, options.Priority, 1)
		if err != nil {
			return false, err
		}
		if p := sequence.physical; p != nil {
			p.blocks[index].blendIndex = slot
		} else {
			sequence.bindings[index].slot = slot
		}
		sequence.attachments = append(sequence.attachments, currentSequenceAttachment{producer: binding.producer, controller: binding.controller, target: binding.target, slot: slot, track: binding.track, source: binding.source})
	}
	sequence.time.activate(options.ResetTime, options.Weight, options.EaseIn, options.Transition)
	sequence.active = false
	return true, nil
}

func (a *CurrentActor) detachSequence(sequence *currentActorSequence) error {
	if err := sequence.validatePhysicalExecution(); err != nil {
		return err
	}
	if !sequence.detaching {
		sequence.link = nil
		sequence.detaching, sequence.detachIndex = true, 0
		a.effects.SequenceDetachCalls++
		a.observeSequenceOperation(CurrentSequenceOperation{Kind: CurrentSequenceDetachOperation, Sequence: sequence.id})
	}
	for sequence.detachIndex < len(sequence.bindings) {
		binding := sequence.bindings[sequence.detachIndex]
		if sequence.bindingUnbound(sequence.detachIndex) {
			sequence.detachIndex++
			continue
		}
		blend, err := sequence.bindingBlend(a, sequence.detachIndex)
		if err != nil {
			return err
		}
		if err = blend.detach(sequence.bindingSlot(sequence.detachIndex)); err != nil {
			return err
		}
		for index, attachment := range sequence.attachments {
			if attachment.source == binding.source && attachment.track == binding.track {
				sequence.attachments = append(sequence.attachments[:index], sequence.attachments[index+1:]...)
				break
			}
		}
		sequence.detachIndex++
	}
	sequence.attachments = nil
	sequence.active = false
	sequence.detaching = false
	sequence.detachIndex = 0
	return nil
}

func (a *CurrentActor) StopSequence(id uint16, easeOut float32, transition bool) (bool, error) {
	if a != nil && a.terminal {
		return false, unsupportedCurrent("terminal Actor cannot execute StopSequence")
	}
	sequence := a.sequence(id)
	if sequence == nil {
		return false, fmt.Errorf("%w %d", ErrAbsentAction, id)
	}
	return a.stopSequence(sequence, easeOut, transition)
}

func (a *CurrentActor) stopSequence(sequence *currentActorSequence, easeOut float32, transition bool) (bool, error) {
	if err := sequence.validatePhysicalExecution(); err != nil {
		return false, err
	}
	if sequence.detaching {
		if err := a.detachSequence(sequence); err != nil {
			return false, err
		}
		return true, nil
	}
	if !finite32(easeOut) {
		return false, errors.New("CURRENT Stop has a nonfinite ease")
	}
	if sequence.time.phase == 0 {
		return false, nil
	}
	detach, err := sequence.time.stop(sequence.timingDefinition(), easeOut, transition)
	if err != nil {
		return false, err
	}
	if detach {
		if err = a.detachSequence(sequence); err != nil {
			return false, err
		}
	}
	return true, nil
}

func (a *CurrentActor) ResetSequenceOffset(id uint16) error {
	if a != nil && a.terminal {
		return unsupportedCurrent("terminal Actor cannot execute ResetSequenceOffset")
	}
	if a == nil {
		return errors.New("nil CURRENT actor")
	}
	s := a.sequence(id)
	if s == nil {
		return fmt.Errorf("%w %d", ErrAbsentAction, id)
	}
	s.time.offset = currentSequenceUnset
	return nil
}

func (a *CurrentActor) RestartSequence(id uint16, options CurrentActivation) (bool, error) {
	if _, err := a.StopSequence(id, 0, false); err != nil {
		return false, err
	}
	return a.ActivateSequence(id, options)
}

func (a *CurrentActor) publishSequence(sequence *currentActorSequence, now float32, mapping bool) error {
	if err := sequence.validatePhysicalExecution(); err != nil {
		return err
	}
	if sequence.detaching {
		return a.detachSequence(sequence)
	}
	p, err := a.updateSequenceClock(sequence, now, mapping)
	if err != nil {
		return err
	}
	if p.detach {
		return a.detachSequence(sequence)
	}
	if !p.publish {
		return nil
	}
	a.effects.SequencePublications++
	a.effects.LastWeight, a.effects.LastEase, a.effects.LastTime = p.weight, p.ease, p.at
	a.observeSequenceOperation(CurrentSequenceOperation{Kind: CurrentSequencePublishOperation, Sequence: sequence.id, Weight: p.weight, Ease: p.ease, Time: p.at})
	sequence.input, sequence.active = p.at, true
	for index := range sequence.bindings {
		if sequence.bindingUnbound(index) {
			continue
		}
		blend, err := sequence.bindingBlend(a, index)
		if err != nil {
			return err
		}
		if err = blend.publish(sequence.bindingSlot(index), p.weight, p.ease, p.at); err != nil {
			return err
		}
	}

	return nil
}

func (a *CurrentActor) hasPublishedInputs() bool {
	if len(a.sequences) == 0 {
		return a.active
	}
	for _, s := range a.sequences {
		if s != nil && s.active {
			return true
		}
	}
	return false
}

func (a *CurrentActor) SequenceState(id uint16) (CurrentSequenceState, error) {
	s := a.sequence(id)
	if s == nil {
		return CurrentSequenceState{}, fmt.Errorf("%w %d", ErrAbsentAction, id)
	}
	return a.sequenceState(s), nil
}

func (a *CurrentActor) sequenceState(s *currentActorSequence) CurrentSequenceState {
	clock := s.time
	if !clock.live {
		clock.construct()
		clock.weight = s.timingDefinition().Weight
	}
	out := CurrentSequenceState{ID: s.id, Managed: s.manager != nil && s.manager.actor == a, LinkedSequence: CurrentNoSequence, Name: s.clip.sequence.Name, Phase: clock.phase, Published: s.active, Weight: clock.weight, Offset: clock.offset, Previous: clock.previous, Unwrapped: clock.unwrapped, Mapped: clock.mapped, EaseStart: clock.easeStart, EaseEnd: clock.easeEnd, Held: clock.held}
	if s.physical != nil {
		out.Name = s.physical.name
	}

	if s.link != nil {
		out.LinkedSequence = s.link.id
	}
	for _, v := range s.attachments {
		out.Attachments = append(out.Attachments, CurrentSequenceAttachment{Controller: v.controller, TargetSlot: v.target, InputSlot: v.slot})
	}
	for index, binding := range s.bindings {
		v := CurrentSequenceBindingState{Controller: binding.controller, TargetSlot: binding.target, InputSlot: s.bindingSlot(index), Bound: !s.bindingUnbound(index), ControllerPresent: !binding.unbound || binding.controllerRetained, SourceRecord: -1}
		if p := s.physical; p != nil {
			v.ControllerPresent = !p.blocks[index].controller.value.isNull()
		}
		track := binding.source
		if track == nil {
			track = binding.track
		}
		if track != nil {
			id := track.sourceInput
			v.SourceRecord, v.Constructed, v.MorphTarget = id.record, id.constructed, observeInputMorphTarget(id)
			if id.file != nil {
				v.SourceSHA256 = id.file.SHA256
			}
		}
		out.Bindings = append(out.Bindings, v)
	}
	return out
}

func (a *CurrentActor) LoadedSequences() []uint16 {
	if a == nil || a.currentActorManager == nil {
		return nil
	}
	out := make([]uint16, 0, len(a.sequences))
	for _, s := range a.sequences {
		if s == nil {
			continue
		}
		out = append(out, s.id)
	}
	return out
}

func (a *CurrentActor) cloneLifecycle(source *CurrentActor) {
	a.cloneActorLifecycle(source, nil, newCurrentAnimationSnapshot())
}

func (a *CurrentActor) cloneActorLifecycle(source *CurrentActor, origins map[*CurrentImport]*CurrentImport, animation *currentAnimationSnapshot) {

	a.physicalActor, a.strongReferences = false, 0
	a.lastRelease, a.allocationRetired = false, false
	xyz := animation.xyz
	a.bools = source.bools.clone()
	var compactCopies *currentCompactCopies
	a.compacts, compactCopies = source.compacts.clone(animation.compacts)
	if source.compacts.inputOrder != nil {
		a.compacts.inputOrder = make(map[any]int, len(source.compacts.inputOrder))
		for input, order := range source.compacts.inputOrder {
			switch input := input.(type) {
			case *currentTransformInterpolator:
				a.compacts.inputOrder[animation.input(input)] = order
			case *currentPoint3Interpolator:
				a.compacts.inputOrder[animation.point3(input)] = order
			case *currentScalarInterpolator:
				a.compacts.inputOrder[animation.scalar(input)] = order
			default:
				if animation.issue == nil {
					animation.issue = unsupportedCurrent("compact input observation has an unqualified physical type")
				}
			}
		}
	}
	if animation.issue == nil {
		animation.issue = compactCopies.issue
	}
	a.floats = source.floats.clone(compactCopies)
	a.points = source.points.clone(compactCopies)
	a.transforms = source.transforms.clone(compactCopies, xyz)
	a.transformXYZ = source.transformXYZ.clone(xyz)
	a.transformData = source.transformData.clone()
	a.lookAts = source.lookAts.clone(animation)
	a.registrations = make([]*currentEventRegistration, len(source.registrations))
	for index, registration := range source.registrations {
		if registration != nil {
			copy := *registration
			a.registrations[index] = &copy
		}
	}
	a.events = slices.Clone(source.events)
	a.chainIDs = slices.Clone(source.chainIDs)
	a.chainWaits = slices.Clone(source.chainWaits)
	a.additionalSequences = slices.Clone(source.additionalSequences)
	a.advancing = false
	a.sequenceOperationObserver = nil
	a.selectStores = nil
	a.cloneActorGraph(source, origins, animation)
}

func (a *CurrentActor) RequestedOneShotSeconds() float32 {
	if a == nil || a.desired == CurrentNoSequence {
		return 0
	}
	s := a.sequence(a.desired)
	if s == nil {
		return 0
	}
	q := s.timingDefinition()
	if q == nil || q.Cycle != 2 || !(q.Frequency > 0) || !finite32(q.Frequency) {
		return 0
	}
	d := (q.Stop - q.Start) / q.Frequency
	if d > 0 && finite32(d) {
		return d
	}
	return 0
}
