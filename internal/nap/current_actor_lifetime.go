// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

type CurrentSequenceHandle struct {
	actor    *CurrentActor
	sequence *currentActorSequence
	owner    *CurrentControllerSequenceSlot
}

func (a *CurrentActor) LoadedSequence(id uint16) (CurrentControllerSequenceReference, bool, error) {
	if a == nil {
		return CurrentControllerSequenceReference{}, false, errors.New("nil CURRENT actor")
	}
	if a.terminal {
		return CurrentControllerSequenceReference{}, false, unsupportedCurrent("terminal Actor cannot query its loaded map")
	}
	sequence := a.loaded.get(id)
	if sequence == nil {
		return CurrentControllerSequenceReference{}, false, nil
	}
	p := sequence.physical
	if p == nil || p.life.terminal || p.life.snapshot {
		return CurrentControllerSequenceReference{}, false, unsupportedCurrent("loaded Sequence has no qualified live physical allocation")
	}
	return CurrentControllerSequenceReference{sequence: p}, true, nil
}

func (a *CurrentActor) RetainSequence(id uint16) (CurrentSequenceHandle, error) {
	if a != nil && a.terminal {
		return CurrentSequenceHandle{}, unsupportedCurrent("terminal Actor cannot execute RetainSequence")
	}
	if a == nil {
		return CurrentSequenceHandle{}, errors.New("nil CURRENT actor")
	}
	sequence := a.sequence(id)
	if sequence == nil {
		return CurrentSequenceHandle{}, fmt.Errorf("%w %d", ErrAbsentAction, id)
	}
	handle := CurrentSequenceHandle{actor: a, sequence: sequence}
	if sequence.physical != nil {
		handle.owner = new(CurrentControllerSequenceSlot)
		if err := handle.owner.Set(CurrentControllerSequenceReference{sequence: sequence.physical}); err != nil {
			return CurrentSequenceHandle{}, err
		}
	}
	return handle, nil
}

func (h CurrentSequenceHandle) Release() error {
	if h.owner == nil {
		return nil
	}
	return h.owner.Clear()
}
func (h CurrentSequenceHandle) valid() error {
	if h.actor == nil || h.sequence == nil {
		return errors.New("invalid CURRENT retained sequence handle")
	}
	if p := h.sequence.physical; p != nil && (p.life.terminal || p.life.snapshot || h.owner == nil || h.owner.Borrow().sequence != p) {
		return unsupportedCurrent("retained Sequence handle has no live caller owner")
	}
	return nil
}
func (h CurrentSequenceHandle) State() (CurrentSequenceState, error) {
	if err := h.valid(); err != nil {
		return CurrentSequenceState{}, err
	}
	return h.actor.sequenceState(h.sequence), nil
}
func (h CurrentSequenceHandle) Activate(options CurrentActivation) (bool, error) {
	if err := h.valid(); err != nil {
		return false, err
	}
	return h.actor.activateSequence(h.sequence, options)
}
func (h CurrentSequenceHandle) Stop(easeOut float32, transition bool) (bool, error) {
	if err := h.valid(); err != nil {
		return false, err
	}
	return h.actor.stopSequence(h.sequence, easeOut, transition)
}

type CurrentSequenceBindingState struct {
	Controller, TargetSlot int
	InputSlot              uint8
	Bound                  bool
	ControllerPresent      bool
	SourceSHA256           string
	SourceRecord           int32
	Constructed            bool
	MorphTarget            *uint32 `json:",omitempty"`
}

func (s *currentActorSequence) unbind() error {
	if p := s.physical; p != nil {

		for index := range p.blocks {
			if err := p.blocks[index].controller.Clear(); err != nil {
				return err
			}
			p.blocks[index].blend = nil
			if index < len(s.bindings) {
				s.bindings[index].unbound = true
				s.bindings[index].miss = bindReleased
				s.bindings[index].producer = nil
				s.bindings[index].controllerRetained = false
			}
		}
		return nil
	}
	for index := range s.bindings {
		s.bindings[index].unbound = true
		s.bindings[index].producer = nil
		s.bindings[index].controllerRetained = false
	}
	return nil
}
func (m *currentLoadedSequences) get(id uint16) *currentActorSequence {
	for n := m.buckets[int(id)%len(m.buckets)]; n != nil; n = n.next {
		if n.id == id {
			return n.sequence
		}
	}
	return nil
}

type CurrentManagerSequenceSlot struct {
	Index    int
	Occupied bool
	ID       uint16
}

func (a *CurrentActor) ManagerSlots() []CurrentManagerSequenceSlot {
	if a == nil || a.currentActorManager == nil {
		return nil
	}
	out := make([]CurrentManagerSequenceSlot, len(a.sequences))
	for index, sequence := range a.sequences {
		out[index] = CurrentManagerSequenceSlot{Index: index, ID: CurrentNoSequence}
		if sequence != nil {
			out[index].Occupied = true
			out[index].ID = sequence.id
		}
	}
	return out
}

func (a *CurrentActor) UnloadSequence(id uint16) (bool, error) {
	if a != nil && a.terminal {
		return false, unsupportedCurrent("terminal Actor cannot execute UnloadSequence")
	}
	if a == nil {
		return false, errors.New("nil CURRENT actor")
	}
	sequence := a.loaded.get(id)
	if sequence == nil {
		return false, nil
	}
	if id == a.current || id == a.pending || id == a.desired || a.hasAdditionalSequence(id) {
		if err := a.Reset(); err != nil {
			return false, err
		}
	}
	if _, err := a.currentActorManager.removeSequence(sequence); err != nil {
		return false, err
	}
	a.loaded.remove(id)
	if sequence == &a.currentActorSequence {
		a.autoActivate = false
	}
	return true, nil
}

func (a *CurrentActor) LoadRetainedSequence(id uint16, handle CurrentSequenceHandle) (bool, error) {
	if a != nil && a.terminal {
		return false, unsupportedCurrent("terminal Actor cannot execute LoadRetainedSequence")
	}
	if err := a.requirePhysicalKFMBody(); err != nil {
		return false, err
	}
	return a.loadRetainedSequence(id, handle, a.bindSequence)
}
func (a *CurrentActor) loadRetainedSequence(id uint16, handle CurrentSequenceHandle, bind func(*currentActorSequence) error) (bool, error) {
	if a == nil {
		return false, errors.New("nil CURRENT actor")
	}
	if err := handle.valid(); err != nil {
		return false, err
	}
	if handle.actor != a {
		return false, unsupportedCurrent("CURRENT retained handle adoption across actors requires the construction/lifetime contract")
	}
	if id >= CurrentNoSequence {
		return false, fmt.Errorf("CURRENT sequence ID %d is a native sentinel", id)
	}
	if err := a.requireKFMAction(id); err != nil {
		return false, err
	}
	if _, err := a.UnloadSequence(id); err != nil {
		return false, err
	}
	return a.acceptSequence(id, handle.sequence, bind)
}
func (a *CurrentActor) acceptSequence(id uint16, sequence *currentActorSequence, bind func(*currentActorSequence) error) (bool, error) {
	accepted, err := a.currentActorManager.addSequence(sequence, bind)
	if err != nil || !accepted {
		return accepted, err
	}
	sequence.id = id
	a.loaded.set(sequence)
	return true, nil
}
