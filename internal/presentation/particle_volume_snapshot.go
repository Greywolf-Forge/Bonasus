// SPDX-License-Identifier: MIT
package presentation

import (
	"fmt"

	"bonasusx5/internal/nap"
)

func (e *ParticleInstance) snapshotVolumeObjects(out *ParticleInstance) {
	for record, input := range e.modifierLinks.inputs {
		if !particleVolumeKind(input.kind) {
			continue
		}
		copy := particleVolumeCurrent{observed: true}
		if e.snapshotValues {
			if input.volume != nil {
				copy = *input.volume
			}
			if e.modifierLinks.physical != nil || e.modifierLinks.payloads != nil ||
				input.volume == nil || !copy.observed || !copy.object.IsNull() {
				copy.suffixIssue = &nap.UnsupportedCurrent{Operation: "Volume snapshot lacks its detached current suffix"}
			}
		} else {
			actual, err := e.currentVolumeObject(record)
			if err != nil {
				copy.suffixIssue = err
			} else if actual.observed {
				copy.suffixIssue = &nap.UnsupportedCurrent{Operation: "physical Volume Object is a detached observation"}
			} else {
				if !actual.object.IsNull() {
					copy.observedObject.present = true
					occurrence, err := currentOwnedParticleOccurrence(e, actual.object)
					if err != nil {
						copy.objectIssue = fmt.Errorf("Volume snapshot Object requires a local AV observation: %w", err)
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
								err = &nap.UnsupportedCurrent{Operation: "Volume snapshot Target has a different current occurrence"}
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
		fresh.volume = &copy
		out.modifierLinks.inputs[record] = fresh
	}
}
