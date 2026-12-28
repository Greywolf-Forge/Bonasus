// SPDX-License-Identifier: MIT
package presentation

import (
	"fmt"

	"bonasusx5/internal/nap"
)

func (e *ParticleInstance) snapshotColliderManager(old, copied *particleColliderManagerCurrent) {
	copied.snapshot = true
	if e.snapshotValues {
		if !old.snapshot || old.parent != e || e.modifierLinks.physical != nil || e.modifierLinks.payloads != nil {
			copied.suffixIssue = &nap.UnsupportedCurrent{Operation: "ColliderManager snapshot lacks its detached suffix"}
		}
		return
	}
	copied.suffixIssue, copied.targetIssue = nil, nil
	actual, err := e.currentColliderManagerForUpdate(old.modifier)
	if err != nil {
		copied.suffixIssue = err
	} else if actual != old {
		copied.suffixIssue = &nap.UnsupportedCurrent{Operation: "ColliderManager snapshot differs from its actual suffix"}
	}
	target, err := e.currentModifierTarget(old.modifier)
	copied.observedTarget = target
	if err != nil || !target.present {
		return
	}
	if e.currentImport == nil {
		copied.targetIssue = &nap.UnsupportedCurrent{Operation: "ColliderManager Target lacks its current import"}
		return
	}
	reference, err := e.currentImport.AVReference(target.occurrence)
	if err == nil {
		var occurrence int
		occurrence, err = currentOwnedParticleOccurrence(e, reference)
		if err == nil && occurrence != target.occurrence {
			err = &nap.UnsupportedCurrent{Operation: "ColliderManager Target has a different current occurrence"}
		}
	}
	copied.targetIssue = err
}

func (e *ParticleInstance) snapshotPlanar(old, copied *particlePlanarCurrent) {
	copied.snapshotObserved = true
	if e.snapshotValues {
		if !old.snapshot || !old.snapshotObserved || !old.physical.IsNull() || !old.objectPhysical.IsNull() {
			copied.virtualIssue = &nap.UnsupportedCurrent{Operation: "Planar snapshot lacks its detached virtual observation"}
		}
		return
	}
	_, copied.virtualIssue = currentPlanarVirtualReceiver(old)
	copied.objectIssue = nil
	if !old.objectPhysical.IsNull() {
		copied.object.present = true
		occurrence, err := currentOwnedParticleOccurrence(e, old.objectPhysical)
		if err != nil {
			copied.objectIssue = fmt.Errorf("Planar snapshot Object requires a local AV observation: %w", err)
		} else {
			copied.object.occurrence = occurrence
		}
		return
	}
	if !old.object.present {
		return
	}
	if e.currentImport == nil {
		copied.objectIssue = &nap.UnsupportedCurrent{Operation: "Planar Object lacks its current import"}
		return
	}
	reference, err := e.currentImport.AVReference(old.object.occurrence)
	if err == nil {
		var occurrence int
		occurrence, err = currentOwnedParticleOccurrence(e, reference)
		if err == nil && occurrence != old.object.occurrence {
			err = &nap.UnsupportedCurrent{Operation: "Planar Object has a different current occurrence"}
		}
	}
	copied.objectIssue = err
}

func (r particleDataOperand) colliderManagerForUpdate(e *ParticleInstance, record int32) (*particleColliderManagerCurrent, error) {
	if r.values == nil {
		return e.currentColliderManagerForUpdate(record)
	}
	if e == nil || e != r.owner || !r.physical.IsNull() || !e.snapshotValues ||
		e.currentImport == nil || e.currentImport.Runtime() != e ||
		!e.modifierLinks.started || e.modifierLinks.physical != nil || e.modifierLinks.payloads != nil {
		return nil, &nap.UnsupportedCurrent{Operation: "Plot ColliderManager lacks its exact copied current bank"}
	}
	if _, _, err := r.plot.Borrow(e.currentImport); err != nil {
		return nil, err
	}
	input, exists := e.modifierLinks.inputs[record]
	manager := e.colliderManagers[record]
	if !exists || input.kind != "NiPSysColliderManager" || manager == nil ||
		manager.parent != e || manager.modifier != record || !manager.snapshot {
		return nil, &nap.UnsupportedCurrent{Operation: "Plot ColliderManager lacks its copied current suffix"}
	}
	if manager.suffixIssue != nil {
		return nil, manager.suffixIssue
	}
	return manager, nil
}

func (r particleDataOperand) planarVirtualReceiver(raw particleCollider) (*particlePlanarCurrent, error) {
	if r.values == nil {
		return currentPlanarVirtualReceiver(raw)
	}
	if r.owner == nil || r.owner.currentImport == nil {
		return nil, &nap.UnsupportedCurrent{Operation: "Plot Planar virtual lacks its copied caller"}
	}
	if _, _, err := r.plot.Borrow(r.owner.currentImport); err != nil {
		return nil, err
	}
	return copiedPlanarVirtualReceiver(raw, r.owner)
}

func copiedPlanarVirtualReceiver(raw particleCollider, owner *ParticleInstance) (*particlePlanarCurrent, error) {
	collider, ok := raw.(*particlePlanarCurrent)
	if !ok || collider == nil || owner == nil || collider.parent != owner ||
		!owner.snapshotValues || owner.currentImport == nil || owner.currentImport.Runtime() != owner ||
		!collider.snapshot || !collider.snapshotObserved || !collider.physical.IsNull() || !collider.objectPhysical.IsNull() {
		return nil, &nap.UnsupportedCurrent{Operation: "Plot Collider virtual lacks its actual copied Planar receiver"}
	}
	if collider.virtualIssue != nil {
		return nil, collider.virtualIssue
	}
	if collider.retired {
		return nil, &nap.UnsupportedCurrent{Operation: "Plot Collider virtual reaches a retired copied Planar"}
	}
	return collider, nil
}
