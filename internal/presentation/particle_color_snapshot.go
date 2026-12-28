// SPDX-License-Identifier: MIT
package presentation

import "bonasusx5/internal/nap"

type particleColorValues struct {
	data                                 nap.CurrentKeyDataReference
	begin, end                           float32
	suffixIssue, trackIssue, strideIssue error
}

func (e *ParticleInstance) SnapshotCurrentKeyData(source nap.CurrentRuntime, keys *nap.CurrentKeyDataSnapshot) error {
	old, ok := source.(*ParticleInstance)
	if !ok || old == nil || e == nil || e == old || keys == nil || !e.snapshotValues ||
		e.source != old.source || e.modifierLinks.physical != nil || e.modifierLinks.payloads != nil {
		return &nap.UnsupportedCurrent{Operation: "Color snapshot suffix lacks its exact copied particle runtime"}
	}
	copied := make(map[int32]*particleColorValues)
	for record, input := range old.modifierLinks.inputs {
		if input.kind != "NiPSysColorModifier" {
			continue
		}
		value := new(particleColorValues)
		if old.snapshotValues {
			previous := old.colorValues[record]
			if old.modifierLinks.physical != nil || old.modifierLinks.payloads != nil || previous == nil {
				value.suffixIssue = &nap.UnsupportedCurrent{Operation: "Color snapshot has no detached current suffix"}
			} else {
				*value = *previous
				value.data = keys.Reference(previous.data)
			}
		} else {
			payload, err := old.currentColorForUpdate(record)
			value.suffixIssue = err
			if err == nil {
				actual := payload.colorData.Borrow()
				value.begin, value.end = payload.colorBegin, payload.colorEnd
				_, value.trackIssue = actual.Track()
				_, _, value.strideIssue = actual.Stride()
				value.data = keys.Reference(actual)
			}
		}
		copied[record] = value
	}
	e.colorValues = copied
	return nil
}

type particleColorUpdateFields struct {
	colorData               nap.CurrentKeyDataReference
	colorBegin, colorEnd    *float32
	trackIssue, strideIssue error
}

func (r particleDataOperand) colorForUpdate(e *ParticleInstance, record int32) (particleColorUpdateFields, error) {
	if r.values == nil {
		payload, err := e.currentColorForUpdate(record)
		if err != nil {
			return particleColorUpdateFields{}, err
		}
		return particleColorUpdateFields{colorData: payload.colorData.Borrow(),
			colorBegin: &payload.colorBegin, colorEnd: &payload.colorEnd}, nil
	}
	if _, err := r.borrow(); err != nil {
		return particleColorUpdateFields{}, err
	}
	if e != r.owner || !e.snapshotValues || !e.modifierLinks.started ||
		e.modifierLinks.physical != nil || e.modifierLinks.payloads != nil {
		return particleColorUpdateFields{}, &nap.UnsupportedCurrent{Operation: "Plot Color lacks its exact copied current bank"}
	}
	input, exists := e.modifierLinks.inputs[record]
	value := e.colorValues[record]
	if !exists || input.kind != "NiPSysColorModifier" || value == nil {
		return particleColorUpdateFields{}, &nap.UnsupportedCurrent{Operation: "Plot Color lacks its copied current suffix"}
	}
	if value.suffixIssue != nil {
		return particleColorUpdateFields{}, value.suffixIssue
	}
	return particleColorUpdateFields{colorData: value.data,
		colorBegin: &value.begin, colorEnd: &value.end,
		trackIssue: value.trackIssue, strideIssue: value.strideIssue}, nil
}
