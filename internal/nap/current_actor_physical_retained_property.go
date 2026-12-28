// SPDX-License-Identifier: MIT
package nap

func (m *currentActorManager) validateRetainedMultiProperty(ref currentUnitPropertyRef) error {
	p := ref.physicalProperty()
	if p == nil || p.terminal || p.retired || ref.origin != m.origin || ref.record < 0 ||
		ref.generated != nil || ref.observation != nil || ref.controllerObserved {
		return unsupportedCurrent("physical retained Multi property has no live SOURCE provenance")
	}
	return nil
}

func (m *currentActorManager) retainedMultiPropertyReference(p *currentPropertyLifetime) (currentUnitPropertyRef, error) {
	var found currentUnitPropertyRef
	for _, object := range m.origin.occurrences {
		if object < 0 || object >= len(m.origin.tree.nodes) {
			continue
		}
		node := m.origin.tree.nodes[object]
		if node.unitProperties == nil {
			continue
		}
		for _, ref := range node.unitProperties.local {
			if ref.physicalProperty() != p {
				continue
			}
			if err := m.validateRetainedMultiProperty(ref); err != nil {
				return currentUnitPropertyRef{}, err
			}
			if found.physicalProperty() != nil && (found.origin != ref.origin || found.record != ref.record) {
				return currentUnitPropertyRef{}, unsupportedCurrent("physical retained Multi old property has ambiguous provenance")
			}
			found = ref
		}
	}
	return found, nil
}

func (m *currentActorManager) detachPhysicalSequenceProperty(wanted *currentTimeController, frame *currentPhysicalSequenceBinding) error {

	property := wanted.propertyTarget
	owner := m
	ref, err := owner.retainedMultiPropertyReference(property)
	if err != nil {
		return err
	}
	if ref.physicalProperty() == nil && m.actor != nil {
		if f := m.actor.physicalRebind; f != nil && f.manager == m && f.old != nil && f.old.origin != m.origin {
			owner = f.old
			ref, err = owner.retainedMultiPropertyReference(property)
			if err != nil {
				return err
			}
		}
	}
	if ref.physicalProperty() == nil {
		return unsupportedCurrent("physical retained Multi old property has no actual local owner")
	}
	var previous *currentTimeController
	for c := property.controller; c != nil; c = c.next {
		if c != wanted {
			previous = c
			continue
		}
		id, err := owner.physicalControllerHandle(c)
		if err != nil {
			return err
		}
		if _, err := owner.controllerChain(int(ref.record)); err != nil {
			return err
		}
		if err := frame.detachTemp.Set(currentSourceRootReference{controller: c}); err != nil {
			return err
		}
		if previous == nil {
			err = setCurrentPropertyController(property, c.next)
		} else {
			err = setCurrentController(&previous.next, c.next)
		}
		if err != nil {
			return err
		}
		owner.detachController(int(ref.record), int32(id))
		if made, ok := owner.created[id]; ok && owner != m {
			made.owner = -1
			owner.created[id] = made
		}
		if err = setCurrentController(&c.next, nil); err != nil {
			return err
		}
		return frame.detachTemp.Set(currentSourceRootReference{})
	}
	return nil
}
