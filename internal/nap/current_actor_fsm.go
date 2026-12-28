// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/pc24"
	"errors"
	"fmt"
	"math"
)

func (a *CurrentActor) RequestSequence(id uint16) error {
	if a != nil && a.terminal {
		return unsupportedCurrent("terminal Actor cannot execute RequestSequence")
	}
	if a == nil {
		return errors.New("nil CURRENT actor")
	}
	if id != CurrentNoSequence && a.sequence(id) == nil {
		return fmt.Errorf("%w %d", ErrAbsentAction, id)
	}
	a.desired = id
	a.recordSelectDesired(id)
	return nil
}

func (a *CurrentActor) sourceEdge(source, target uint16) (KFMTransition, bool, error) {
	if a.physicalCtorPhase != 0 {
		return a.physicalKFM.Borrow().Transition(source, target)
	}
	if a.definition == nil {
		return KFMTransition{}, false, errors.New("CURRENT actor has no KFM edge definition")
	}
	from, err := a.definition.Action(source)
	if err != nil {
		return KFMTransition{}, false, err
	}
	for _, edge := range from.Transitions {
		if uint16(edge.Target) != target {
			continue
		}
		switch edge.Kind {
		case 4, 5:
			index := edge.Kind - 4
			edge.Kind = a.definition.DefaultKinds[index]
			edge.ValueBits = math.Float32bits(a.definition.DefaultDurations[index])
		}
		return edge, true, nil
	}
	return KFMTransition{}, false, nil
}

func (a *CurrentActor) beginActorTransition(targetID uint16, edge KFMTransition) error {
	source, target := a.sequence(a.current), a.sequence(targetID)
	if source == nil || target == nil {
		return errors.New("CURRENT transition lost its loaded source/target")
	}
	if edge.Kind > 3 {
		return unsupportedCurrent("CURRENT actor KFM transition kind %d", edge.Kind)
	}
	duration := math.Float32frombits(edge.ValueBits)
	if !finite32(duration) {
		return errors.New("CURRENT KFM transition duration is nonfinite")
	}
	a.transitionKind, a.transitionDuration = edge.Kind, duration
	a.transitionStart = a.actorNow
	a.transitionMarker = ""
	a.transitionSourceMarker = ""
	a.transitionPairs = edge.TextPairs
	a.transitionMarkerPresent = false
	a.deferred = false
	if edge.Kind == 0 && len(edge.TextPairs) != 0 {
		if err := a.publishSequence(source, a.actorNow, false); err != nil {
			return err
		}
		a.transitionStart = math.MaxFloat32
		for _, pair := range edge.TextPairs {
			if pair[0] == "" {
				a.transitionStart = a.actorNow
				a.transitionMarker = pair[1]
				a.transitionSourceMarker = pair[0]
				a.transitionMarkerPresent = true
				break
			}
			due, _, err := source.nextTextDue(pair[0], a.actorNow)
			if err != nil {
				return err
			}
			if due != currentSequenceUnset && a.actorNow <= due && due < a.transitionStart {
				a.transitionStart = due
				a.transitionMarker = pair[1]
				a.transitionSourceMarker = pair[0]
				a.transitionMarkerPresent = true
			}
		}
	}
	a.transitionEnd = float32(pc24.Add(float64(a.transitionStart), float64(duration)))
	if err := a.publishSequence(target, a.actorNow, false); err != nil {
		return err
	}
	if edge.Kind <= 2 {
		a.transitionSourceTime = source.time.mapped
	}
	if edge.Kind == 0 {
		if a.transitionStart == a.actorNow {
			at := target.targetMarkerTime(a.transitionMarker)
			if _, err := a.TransitionSequences(source.id, target.id, CurrentSequenceTransition{Kind: 0, Duration: duration, TargetTime: at, SourceWeight: 1, TargetWeight: 1}); err != nil {
				return err
			}
		} else {
			delta := float32(pc24.Sub(float64(a.transitionStart), float64(a.actorNow)))
			look, err := source.time.mapInput(source.timingDefinition(), delta, false)
			if err != nil {
				return err
			}
			a.transitionSourceTime = float32(pc24.Add(float64(look), float64(a.transitionSourceTime)))
			a.deferred = true
		}
		a.actorPhase = 1
	} else if edge.Kind == 1 {
		if _, err := a.TransitionSequences(source.id, target.id, CurrentSequenceTransition{Kind: 1, Duration: duration, SourceWeight: 1, TargetWeight: 1}); err != nil {
			return err
		}
		a.actorPhase = 2
	} else if edge.Kind == 2 {
		if _, err := a.TransitionSequences(source.id, target.id, CurrentSequenceTransition{Kind: 2, Duration: duration, TargetWeight: 1, ResetTargetTime: true}); err != nil {
			return err
		}
		a.actorPhase = 3
	}
	a.pending = targetID
	a.callbacksDirty = true
	return nil
}

func (a *CurrentActor) Advance(seconds float64, receive func(CurrentAnimationEvent)) error {
	if receive == nil {
		return a.AdvanceWithReceiver(seconds, nil)
	}
	return a.AdvanceWithReceiver(seconds, func(event CurrentAnimationEvent) error {
		receive(event)
		return nil
	})
}

func (a *CurrentActor) AdvanceWithReceiver(seconds float64, receive func(CurrentAnimationEvent) error) error {
	if a != nil && a.terminal {
		return unsupportedCurrent("terminal Actor cannot execute AdvanceWithReceiver")
	}
	if err := a.requirePhysicalKFMBody(); err != nil {
		return err
	}
	if a == nil {
		return errors.New("nil CURRENT actor")
	}
	now := float32(seconds)
	if !finite32(now) {
		return errors.New("CURRENT actor time is nonfinite")
	}
	if a.advancing {
		return unsupportedCurrent("recursive CURRENT actor Advance")
	}
	a.advancing = true
	defer func() { a.advancing = false }()
	a.actorNow = now
	if err := a.dispatchEvents(receive); err != nil {
		return err
	}
	if a.actorPhase != 0 {
		if a.deferred && a.transitionStart <= now {
			if a.actorPhase == 1 {
				duration := float32(pc24.Sub(float64(a.transitionEnd), float64(a.transitionStart)))
				target := a.sequence(a.pending)
				if target == nil {
					return errors.New("CURRENT deferred transition lost target")
				}
				if _, err := a.TransitionSequences(a.current, a.pending, CurrentSequenceTransition{Kind: 0, Duration: duration, TargetTime: target.targetMarkerTime(a.transitionMarker), SourceWeight: 1, TargetWeight: 1}); err != nil {
					return err
				}
				a.transitionStart = now
				a.transitionEnd = float32(pc24.Add(float64(now), float64(duration)))
			}
			a.deferred = false
		}
		if now > a.transitionEnd {
			a.current = a.pending
			a.pending = CurrentNoSequence
			a.actorPhase = 0
			a.callbacksDirty = true
		}
		return nil
	}
	if a.lastCallbackDue < now {
		a.callbacksDirty = false
		if err := a.rebuildEvents(); err != nil {
			return err
		}
	}
	targetID, early, err := a.chainTarget()
	if err != nil {
		return err
	}
	if early {
		return nil
	}
	if targetID != a.current {
		if targetID == CurrentNoSequence {
			if err := a.immediateEvents(CurrentDeactivationEvent, receive); err != nil {
				return err
			}
			old := a.current
			a.current = CurrentNoSequence
			if old != CurrentNoSequence {
				if _, err := a.StopSequence(old, 0, false); err != nil {
					return err
				}
			}
			return nil
		}
		if a.current == CurrentNoSequence {
			id := targetID
			if _, err := a.ActivateSequence(id, CurrentActivation{ResetTime: true, Weight: 1}); err != nil {
				return err
			}
			a.current = id
			if err := a.immediateEvents(CurrentActivationEvent, receive); err != nil {
				return err
			}
			if err := a.Publish(float64(now)); err != nil {
				return err
			}
			a.callbacksDirty = false
			if err := a.rebuildEvents(); err != nil {
				return err
			}
			return a.dispatchEvents(receive)
		}
		edge, found, err := a.sourceEdge(a.current, targetID)
		if err != nil {
			return err
		}
		if found {
			if edge.Kind == 3 {
				targetID, edge, err = a.expandActorChain(targetID, edge)
				if err != nil {
					return err
				}
			}
			if err := a.beginActorTransition(targetID, edge); err != nil {
				return err
			}
		}
	}
	if a.callbacksDirty {
		a.callbacksDirty = false
		return a.rebuildEvents()
	}
	return nil
}

type CurrentActorState struct {
	Current, Desired, Pending                                  uint16
	Phase                                                      uint32
	Time, TransitionStart, TransitionEnd, TransitionSourceTime float32
	Deferred, CallbacksDirty                                   bool
	LastCallbackDue                                            float32
	ChainActive                                                bool
	ChainTime                                                  float32
	ChainIDs                                                   []uint16
	ChainWaits                                                 []float32
	LoadedOrder                                                []uint16
	ManagerSlots                                               []CurrentManagerSequenceSlot
	AdditionalSequences                                        []uint16
	PendingEvents                                              []CurrentAnimationEvent
	Effects                                                    CurrentActorEffects
}

func (a *CurrentActor) State() CurrentActorState {
	return CurrentActorState{AdditionalSequences: append([]uint16(nil), a.additionalSequences...), ManagerSlots: a.ManagerSlots(), LoadedOrder: a.loadedSequenceOrder(), ChainActive: a.chainActive, ChainTime: a.chainAt, ChainIDs: append([]uint16(nil), a.chainIDs...), ChainWaits: append([]float32(nil), a.chainWaits...), Current: a.current, Desired: a.desired, Pending: a.pending, Phase: a.actorPhase, Time: a.actorNow, TransitionStart: a.transitionStart, TransitionEnd: a.transitionEnd, TransitionSourceTime: a.transitionSourceTime, Deferred: a.deferred, CallbacksDirty: a.callbacksDirty, LastCallbackDue: a.lastCallbackDue, PendingEvents: append([]CurrentAnimationEvent(nil), a.events...), Effects: a.effects}
}
