// SPDX-License-Identifier: MIT
package nap

import "errors"

func (a *CurrentActor) ObserveEffectBody(event CurrentAnimationEvent) (CurrentAVReference, error) {
	if a == nil || a.physicalCtorPhase != 3 || a.terminal || a.retired || a.physicalRebind != nil || a.physicalBody.pendingRetain {
		return CurrentAVReference{}, errors.New("EFFECT lacks its completed physical Actor")
	}
	node := a.physicalBody.node
	if node == nil {
		return CurrentAVReference{}, unsupportedCurrent("EFFECT reached a NULL actual Actor BODY")
	}
	if node.record == nil || node.replaced || node.effectSnapshot || node.effectLifetime == nil || node.effectLifetime.terminal || node.effectLifetime.retired {
		return CurrentAVReference{}, errors.New("EFFECT reached an unavailable live physical BODY")
	}
	if a.currentActorManager == nil || a.currentControllerBank == nil || a.origin == nil || a.origin.tree == nil {
		return CurrentAVReference{}, errors.New("EFFECT lacks its current Actor namespace")
	}
	if _, err := a.origin.tree.ActorView(a); err != nil {
		return CurrentAVReference{}, err
	}
	if event.Kind != CurrentTextEvent || len(a.events) == 0 {
		return CurrentAVReference{}, errors.New("EFFECT is outside its reached TextKey callback")
	}
	pending := a.events[0]
	pending.ActorTime = a.actorNow
	if pending != event {
		return CurrentAVReference{}, errors.New("EFFECT changed its reached TextKey head")
	}
	return a.origin.tree.AVReference(a.body)
}
