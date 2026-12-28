// SPDX-License-Identifier: MIT
package nap

func (a *currentActorManager) bindAlphaTarget(sequence *currentActorSequence, target int, track *trackBinding) (bool, error) {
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
		if a.controllerKind(id) != "NiAlphaController" || a.removed[int(id)] {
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
