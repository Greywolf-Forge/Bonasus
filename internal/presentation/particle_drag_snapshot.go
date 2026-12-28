// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

func (e *ParticleInstance) snapshotDragObjects(out *ParticleInstance) error {
	for record, input := range e.modifierLinks.inputs {
		if input.kind != "NiPSysDragModifier" {
			continue
		}
		copy := particleDragCurrent{observed: true}
		if e.snapshotValues {
			if input.drag != nil {
				copy = *input.drag
			}
			if e.modifierLinks.physical != nil || e.modifierLinks.payloads != nil ||
				input.drag == nil || !copy.observed || !copy.object.IsNull() {
				copy.suffixIssue = &nap.UnsupportedCurrent{Operation: "Drag snapshot lacks its detached current suffix"}
			}
		} else {
			actual, err := e.currentDragForUpdate(record)
			if err != nil {
				copy.suffixIssue = err
			} else if actual.observed {
				copy = *actual
				copy.objectReadIssue = errors.New("drag object is a detached snapshot")
			} else {
				copy = *actual
				copy.observedObject = particleMeshRef{}
				copy.suffixIssue, copy.objectReadIssue, copy.objectIssue, copy.targetIssue = nil, nil, nil, nil
				if !actual.object.IsNull() {
					copy.observedObject.present = true
					occurrence, err := currentOwnedParticleOccurrence(e, actual.object)
					if err != nil {
						copy.objectIssue = fmt.Errorf("Drag snapshot Object requires a local AV observation: %w", err)
					} else {
						copy.observedObject.occurrence = occurrence
					}
				}

				if copy.observedObject.present && copy.objectIssue == nil {
					target, err := e.currentModifierTarget(record)
					if err == nil && target.present {
						reference, err := e.currentImport.AVReference(target.occurrence)
						if err == nil {
							var occurrence int
							occurrence, err = currentOwnedParticleOccurrence(e, reference)
							if err == nil && occurrence != target.occurrence {
								err = &nap.UnsupportedCurrent{Operation: "Drag snapshot Target has a different current occurrence"}
							}
						}
						copy.targetIssue = err
					}
				}
			}
		}
		copy.object = nap.CurrentAVReference{}
		copy.observed = true
		fresh := out.modifierLinks.inputs[record]
		fresh.drag = &copy
		out.modifierLinks.inputs[record] = fresh
	}
	return nil
}

func (r particleDataOperand) dragForUpdate(e *ParticleInstance, record int32) (*particleDragCurrent, error) {
	if r.values == nil {
		return e.currentDragForUpdate(record)
	}
	if e == nil || e != r.owner || e.currentImport == nil || e.currentImport.Runtime() != e ||
		!e.snapshotValues || !e.modifierLinks.started ||
		e.modifierLinks.physical != nil || e.modifierLinks.payloads != nil {
		return nil, &nap.UnsupportedCurrent{Operation: "Plot Drag lacks its exact copied current bank"}
	}
	if _, _, err := r.plot.Borrow(e.currentImport); err != nil {
		return nil, err
	}
	input, exists := e.modifierLinks.inputs[record]
	drag := input.drag
	if !exists || input.kind != "NiPSysDragModifier" || drag == nil ||
		!drag.observed || !drag.object.IsNull() {
		return nil, &nap.UnsupportedCurrent{Operation: "Plot Drag lacks its copied current suffix"}
	}
	if drag.suffixIssue != nil {
		return nil, drag.suffixIssue
	}
	return drag, nil
}

func (r particleDataOperand) dragObjectWorld(e *ParticleInstance, drag *particleDragCurrent) (lsystem.DefinitionTransform, error) {
	if r.values == nil {
		return drag.world(e)
	}
	if _, _, err := r.plot.Borrow(e.currentImport); err != nil {
		return lsystem.DefinitionTransform{}, err
	}
	if drag.objectIssue != nil {
		return lsystem.DefinitionTransform{}, drag.objectIssue
	}
	return e.currentImport.World(drag.observedObject.occurrence)
}

func (r particleDataOperand) dragTargetWorld(e *ParticleInstance, drag *particleDragCurrent, target particleMeshRef) (lsystem.DefinitionTransform, error) {
	if r.values == nil {
		return e.World(target.occurrence)
	}
	if _, _, err := r.plot.Borrow(e.currentImport); err != nil {
		return lsystem.DefinitionTransform{}, err
	}
	if drag.targetIssue != nil {
		return lsystem.DefinitionTransform{}, drag.targetIssue
	}
	return e.currentImport.World(target.occurrence)
}
