// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

func (e *ParticleInstance) snapshotGravityObjects(out *ParticleInstance) {
	for record, input := range e.modifierLinks.inputs {
		if input.kind != "NiPSysGravityModifier" {
			continue
		}
		fresh := out.modifierLinks.inputs[record]
		if fresh.gravity == nil {
			fresh.gravity = &particleGravityCurrent{observed: true}
		}
		gravity := fresh.gravity
		if e.snapshotValues {
			if e.modifierLinks.physical != nil || e.modifierLinks.payloads != nil ||
				input.gravity == nil || !input.gravity.observed || !input.gravity.object.IsNull() {
				gravity.suffixIssue = &nap.UnsupportedCurrent{Operation: "Gravity snapshot lacks its detached current suffix"}
			}

		} else {
			*gravity = particleGravityCurrent{observed: true}
			actual, err := e.currentGravityForUpdate(record)
			if err != nil {
				gravity.suffixIssue = err
			} else if actual.observed {
				gravity.suffixIssue = errors.New("Gravity Object is a detached observation")
			} else {
				*gravity = *actual
				gravity.object = nap.CurrentAVReference{}
				gravity.observed = true
				gravity.observedObject = particleMeshRef{}
				gravity.suffixIssue, gravity.objectIssue, gravity.targetIssue = nil, nil, nil
				if !actual.object.IsNull() {
					gravity.observedObject.present = true
					occurrence, err := currentOwnedParticleOccurrence(e, actual.object)
					if err != nil {
						gravity.objectIssue = fmt.Errorf("Gravity snapshot Object requires a local AV observation: %w", err)
					} else {
						gravity.observedObject.occurrence = occurrence
					}
				}

				if gravity.observedObject.present && gravity.objectIssue == nil {
					target, err := e.currentModifierTarget(record)
					if err == nil && target.present {
						reference, err := e.currentImport.AVReference(target.occurrence)
						if err == nil {
							var occurrence int
							occurrence, err = currentOwnedParticleOccurrence(e, reference)
							if err == nil && occurrence != target.occurrence {
								err = &nap.UnsupportedCurrent{Operation: "Gravity snapshot Target has a different current occurrence"}
							}
						}
						gravity.targetIssue = err
					}
				}
			}
		}
		out.modifierLinks.inputs[record] = fresh
	}
}

func (r particleDataOperand) gravityForUpdate(e *ParticleInstance, record int32) (*particleGravityCurrent, error) {
	if r.values == nil {
		return e.currentGravityForUpdate(record)
	}
	if _, err := r.borrow(); err != nil {
		return nil, err
	}
	if e != r.owner || !e.snapshotValues || !e.modifierLinks.started ||
		e.modifierLinks.physical != nil || e.modifierLinks.payloads != nil {
		return nil, &nap.UnsupportedCurrent{Operation: "Plot Gravity lacks its exact copied current bank"}
	}
	input, exists := e.modifierLinks.inputs[record]
	gravity := input.gravity
	if !exists || input.kind != "NiPSysGravityModifier" || gravity == nil ||
		!gravity.observed || !gravity.object.IsNull() {
		return nil, &nap.UnsupportedCurrent{Operation: "Plot Gravity lacks its copied current suffix"}
	}
	if gravity.suffixIssue != nil {
		return nil, gravity.suffixIssue
	}
	return gravity, nil
}

func (r particleDataOperand) gravityHasObject(gravity *particleGravityCurrent) bool {
	if r.values == nil {
		return !gravity.object.IsNull()
	}
	return gravity.observedObject.present
}

func (r particleDataOperand) gravityObjectWorld(e *ParticleInstance, gravity *particleGravityCurrent) (lsystem.DefinitionTransform, error) {
	if r.values == nil {
		tree, occurrence, err := gravity.object.Resolve()
		if err != nil {
			return lsystem.DefinitionTransform{}, err
		}
		return tree.World(occurrence)
	}
	if _, err := r.borrow(); err != nil {
		return lsystem.DefinitionTransform{}, err
	}
	if e != r.owner || gravity == nil || !gravity.observed || !gravity.object.IsNull() || !gravity.observedObject.present {
		return lsystem.DefinitionTransform{}, &nap.UnsupportedCurrent{Operation: "Plot Gravity Object lacks its copied namespace"}
	}
	if gravity.objectIssue != nil {
		return lsystem.DefinitionTransform{}, gravity.objectIssue
	}
	return e.currentImport.World(gravity.observedObject.occurrence)
}

func (r particleDataOperand) gravityTargetWorld(e *ParticleInstance, gravity *particleGravityCurrent, target particleMeshRef) (lsystem.DefinitionTransform, error) {
	if r.values == nil {
		if e.currentImport == nil {
			return lsystem.DefinitionTransform{}, errors.New("Gravity Target.World lacks its actual CURRENT import")
		}
		targetReference, err := e.currentImport.AVReference(target.occurrence)
		if err != nil {
			return lsystem.DefinitionTransform{}, err
		}
		targetTree, targetObject, err := targetReference.Resolve()
		if err != nil {
			return lsystem.DefinitionTransform{}, err
		}
		return targetTree.World(targetObject)
	}
	if _, err := r.borrow(); err != nil {
		return lsystem.DefinitionTransform{}, err
	}
	if e != r.owner || gravity == nil || !gravity.observed || !gravity.object.IsNull() || !target.present {
		return lsystem.DefinitionTransform{}, &nap.UnsupportedCurrent{Operation: "Plot Gravity Target lacks its copied namespace"}
	}
	if gravity.targetIssue != nil {
		return lsystem.DefinitionTransform{}, gravity.targetIssue
	}
	return e.currentImport.World(target.occurrence)
}
