// SPDX-License-Identifier: MIT
package presentation

import (
	"slices"

	"bonasusx5/internal/nap"
)

type particleBoundValues struct {
	current     particleBoundCurrent
	suffixIssue error
}

func snapshotParticleBoundCurrent(source particleBoundCurrent) particleBoundCurrent {
	if source.buffer != nil {
		buffer := *source.buffer
		buffer.buckets = slices.Clone(source.buffer.buckets)
		source.buffer = &buffer
	}
	return source
}

func (e *ParticleInstance) snapshotCurrentBounds(out *ParticleInstance) {
	for record, input := range e.modifierLinks.inputs {
		if input.kind != "NiPSysBoundUpdateModifier" {
			continue
		}
		value := new(particleBoundValues)
		if e.snapshotValues {
			previous := input.bound
			if e.modifierLinks.physical != nil || e.modifierLinks.payloads != nil || previous == nil {
				value.suffixIssue = &nap.UnsupportedCurrent{Operation: "Bound snapshot has no detached current suffix"}
			} else {
				*value = *previous
				value.current = snapshotParticleBoundCurrent(previous.current)
			}
		} else {
			actual, err := e.currentBound(record)
			value.suffixIssue = err
			if err == nil {
				value.current = snapshotParticleBoundCurrent(*actual)
			}
		}
		copied := out.modifierLinks.inputs[record]
		copied.bound = value
		out.modifierLinks.inputs[record] = copied
	}
}

func (r particleDataOperand) bound(e *ParticleInstance, record int32) (*particleBoundCurrent, error) {
	if r.values == nil {
		return e.currentBound(record)
	}
	if _, err := r.borrow(); err != nil {
		return nil, err
	}
	if e != r.owner || !e.snapshotValues || !e.modifierLinks.started ||
		e.modifierLinks.physical != nil || e.modifierLinks.payloads != nil {
		return nil, &nap.UnsupportedCurrent{Operation: "Plot Bound lacks its exact copied current bank"}
	}
	input, exists := e.modifierLinks.inputs[record]
	if !exists || input.kind != "NiPSysBoundUpdateModifier" || input.bound == nil {
		return nil, &nap.UnsupportedCurrent{Operation: "Plot Bound lacks its copied current suffix"}
	}
	if input.bound.suffixIssue != nil {
		return nil, input.bound.suffixIssue
	}
	return &input.bound.current, nil
}
