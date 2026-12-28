// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/pc24"
	"errors"
	"math"
	"strings"
)

type CurrentEventKind uint32

const (
	CurrentActivationEvent CurrentEventKind = iota
	CurrentDeactivationEvent
	CurrentTextEvent
	CurrentCompletionEvent
)

type CurrentEventRegistration struct {
	Kind     CurrentEventKind
	Sequence uint16
	Text     string
}
type currentEventRegistration struct {
	CurrentEventRegistration
	id              uint64
	slot            uint16
	matchedSequence uint16
	matchedKey      int
}
type CurrentAnimationEvent struct {
	Kind               CurrentEventKind
	Sequence           uint16
	Registration       uint64
	Slot               uint16
	TextKey            int
	Text               string
	ActorTime, DueTime float32
}

func sourceCString(s string) string {
	if at := strings.IndexByte(s, 0); at >= 0 {
		return s[:at]
	}
	return s
}
func (s *currentActorSequence) textKeys() []NIFTextKey {
	if s != nil && s.physical != nil {
		if s.physical.life.terminal {
			return nil
		}
		if e := s.physical.text.value.extra; e != nil {
			if s.physical.life.snapshot {

				if e.current == nil {
					return e.keys
				}
				return nil
			}
			if e.current != nil && !e.current.terminal {
				return e.keys
			}
		}
		return nil
	}
	if s == nil || s.clip == nil || s.clip.source == nil || s.clip.sequence.Text < 0 || int(s.clip.sequence.Text) >= len(s.clip.source.Records) {
		return nil
	}
	return s.clip.source.Records[s.clip.sequence.Text].Text
}
func (s *currentActorSequence) firstText(text string) (float32, int) {
	text = sourceCString(text)
	for index, key := range s.textKeys() {
		if sourceCString(key.Value) == text {
			return key.Time, index
		}
	}
	return currentSequenceUnset, -1
}
func (s *currentActorSequence) targetMarkerTime(marker string) float32 {
	if marker == "" {
		return 0
	}
	at, _ := s.firstText(marker)
	if at == currentSequenceUnset {
		return 0
	}
	return at
}

func (s *currentActorSequence) nextTextDue(text string, now float32) (float32, int, error) {
	input := float32(pc24.Add(float64(now), float64(s.time.offset)))
	mapped, err := s.time.mapInput(s.timingDefinition(), input, false)
	if err != nil {
		return 0, -1, err
	}
	loop := s.timingDefinition().Cycle == 0
	firstPast := loop
	chosen := s.timingDefinition().Start
	matched := -1
	text = sourceCString(text)
	for index, key := range s.textKeys() {
		if sourceCString(key.Value) != text {
			continue
		}
		matched = index
		if mapped <= key.Time {
			chosen = key.Time
			loop = false
			break
		}
		if firstPast {
			firstPast = false
			chosen = key.Time
		}
	}
	if matched < 0 {
		return currentSequenceUnset, -1, nil
	}
	if loop {
		chosen = float32(pc24.Add(pc24.Sub(float64(s.timingDefinition().Stop), float64(s.timingDefinition().Start)), float64(chosen)))
	}
	due := float32(pc24.Add(pc24.Div(pc24.Sub(float64(chosen), float64(mapped)), float64(s.timingDefinition().Frequency)), float64(now)))
	return due, matched, nil
}

func (a *CurrentActor) RegisterEvent(options CurrentEventRegistration) (uint64, error) {
	if options.Kind > CurrentCompletionEvent {
		return 0, errors.New("CURRENT callback kind is outside native table")
	}
	if options.Sequence == CurrentNoSequence {
		return 0, unsupportedCurrent("CURRENT no-sequence sentinel cannot name a callback target")
	}
	if options.Kind == CurrentTextEvent {
		options.Text = sourceCString(options.Text)
	}
	slot := 0
	for slot < len(a.registrations) && a.registrations[slot] != nil {
		slot++
	}
	if slot >= math.MaxUint16 {
		return 0, errors.New("CURRENT callback slots overflow native ushort")
	}
	a.nextRegistration++
	registration := &currentEventRegistration{CurrentEventRegistration: options, id: a.nextRegistration, slot: uint16(slot), matchedSequence: CurrentNoSequence, matchedKey: -1}
	if slot == len(a.registrations) {
		a.registrations = append(a.registrations, registration)
	} else {
		a.registrations[slot] = registration
	}
	a.callbacksDirty = true
	a.recordSelectRegistration(registration)
	return registration.id, nil
}
func (a *CurrentActor) UnregisterEvent(id uint64) bool {
	for index, registration := range a.registrations {
		if registration != nil && registration.id == id {
			a.registrations[index] = nil
			a.callbacksDirty = true
			return true
		}
	}
	return false
}
func (a *CurrentActor) MarkCallbacksDirty() {
	a.callbacksDirty = true
	a.recordSelectDirty()
}

func (a *CurrentActor) dispatchEvents(receive func(CurrentAnimationEvent) error) error {
	if receive == nil {
		return nil
	}
	delivered := false
	for len(a.events) != 0 && a.actorNow > a.events[0].DueTime {
		event := a.events[0]
		event.ActorTime = a.actorNow
		a.effects.Callbacks++

		if err := receive(event); err != nil {
			return err
		}
		a.events = a.events[1:]
		delivered = true
	}
	if delivered {
		a.callbacksDirty = true
	}
	return nil
}
func (a *CurrentActor) immediateEvents(kind CurrentEventKind, receive func(CurrentAnimationEvent) error) error {
	for index := 0; index < len(a.registrations); index++ {
		registration := a.registrations[index]
		if registration == nil || registration.Kind != kind {
			continue
		}
		if err := a.visitRegistrationSequences(registration, func(id uint16) error {
			if id != a.current {
				return nil
			}
			if receive == nil {
				return unsupportedCurrent("CURRENT immediate callback has a nil source receiver")
			}
			a.effects.Callbacks++
			return receive(CurrentAnimationEvent{Kind: kind, Sequence: id, Registration: registration.id, Slot: registration.slot, TextKey: -1, ActorTime: a.actorNow, DueTime: a.actorNow})
		}); err != nil {
			return err
		}
	}
	return nil
}

func (a *CurrentActor) pendingTextProjection(target *currentActorSequence) (float32, error) {
	sourceTime := a.transitionSourceTime
	if sourceTime == currentSequenceUnset {
		sourceTime = 0
	}
	edge := KFMTransition{Kind: a.transitionKind, ValueBits: math.Float32bits(a.transitionDuration), TextPairs: a.transitionPairs}
	projection, err := a.transitionProjection(a.current, target.id, edge, sourceTime, sourceTime)
	return projection.time, err
}
func (a *CurrentActor) callbackDue(registration *currentEventRegistration) (float32, int, error) {
	return a.callbackDueFor(registration, registration.Sequence)
}
func (a *CurrentActor) callbackDueFor(registration *currentEventRegistration, id uint16) (float32, int, error) {
	if registration.Kind > CurrentCompletionEvent {
		return currentSequenceUnset, -1, nil
	}
	if registration.Kind == CurrentCompletionEvent {
		temporary := &currentEventRegistration{CurrentEventRegistration: CurrentEventRegistration{Kind: CurrentTextEvent, Sequence: id, Text: "end"}, matchedKey: -1}
		due, _, err := a.callbackDue(temporary)
		return due, -1, err
	}
	switch registration.Kind {
	case CurrentActivationEvent:
		due, err := a.activationDue(id)
		return due, -1, err
	case CurrentDeactivationEvent:
		due, err := a.deactivationDue(id)
		return due, -1, err
	}
	text := registration.Text
	s := a.sequence(id)
	if s == nil {
		return currentSequenceUnset, -1, nil
	}
	if a.hasAdditionalSequence(id) {
		due, key, err := s.nextTextDue(text, a.actorNow)
		if key >= 0 {
			registration.matchedSequence, registration.matchedKey = id, key
		}
		if err != nil {
			return 0, -1, err
		}
		if due == currentSequenceUnset || !(due >= a.actorNow) {
			return currentSequenceUnset, -1, nil
		}
		return due, key, nil
	}
	if id == a.current {
		due, key, err := s.nextTextDue(text, a.actorNow)
		if key >= 0 {
			registration.matchedSequence, registration.matchedKey = id, key
		}
		if err != nil {
			return 0, -1, err
		}
		if due == currentSequenceUnset || !(a.actorNow <= due) {
			return currentSequenceUnset, -1, nil
		}
		if due == a.actorNow {
			first, firstKey := s.firstText(text)
			registration.matchedSequence, registration.matchedKey = id, firstKey
			key = firstKey
			if first != s.timingDefinition().Start {
				return currentSequenceUnset, -1, nil
			}
		}
		if a.pending != CurrentNoSequence && due > a.transitionStart {
			return currentSequenceUnset, -1, nil
		}
		return due, key, nil
	}
	return a.forecastTextDue(registration, id)
}
func (a *CurrentActor) rebuildEvents() error {
	a.effects.CallbackRebuilds++
	a.events = nil
	for index := 0; index < len(a.registrations); index++ {
		registration := a.registrations[index]
		if registration == nil {
			continue
		}
		if err := a.visitRegistrationSequences(registration, func(id uint16) error {
			due, key, err := a.callbackDueFor(registration, id)
			if err != nil {
				return err
			}
			if due == currentSequenceUnset {
				return nil
			}
			event := CurrentAnimationEvent{Kind: registration.Kind, Sequence: id, Registration: registration.id, Slot: registration.slot, TextKey: key, DueTime: due}
			if key >= 0 {
				event.Text = a.sequence(id).textKeys()[key].Value
			}
			at := 0
			for at < len(a.events) && !(a.events[at].DueTime > due) {
				at++
			}
			a.events = append(a.events, CurrentAnimationEvent{})
			copy(a.events[at+1:], a.events[at:])
			a.events[at] = event
			return nil
		}); err != nil {
			return err
		}
	}
	a.lastCallbackDue = math.MaxFloat32
	if len(a.events) != 0 {
		a.lastCallbackDue = a.events[len(a.events)-1].DueTime
	}
	return nil
}

type CurrentEventRegistrationState struct {
	ID              uint64
	Slot            uint16
	Options         CurrentEventRegistration
	MatchedSequence uint16
	MatchedTextKey  int
}

func (a *CurrentActor) EventRegistrations() []CurrentEventRegistrationState {
	var out []CurrentEventRegistrationState
	for _, r := range a.registrations {
		if r != nil {
			out = append(out, CurrentEventRegistrationState{ID: r.id, Slot: r.slot, Options: r.CurrentEventRegistration, MatchedSequence: r.matchedSequence, MatchedTextKey: r.matchedKey})
		}
	}
	return out
}
