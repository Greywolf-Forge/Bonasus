// SPDX-License-Identifier: MIT
package nap

import "slices"

func newCurrentCompactCopies() *currentCompactCopies {
	return &currentCompactCopies{
		data:    make(map[*currentCompactData]*currentCompactData),
		basis:   make(map[*currentCompactBasis]*currentCompactBasis),
		records: make(map[*KFRecord]*KFRecord),
		inputs:  make(map[*currentCompactInput]*currentCompactInput),
	}
}

func (m *currentCompactCopies) cloneData(source *currentCompactData) *currentCompactData {
	if source == nil {
		return nil
	}
	if copy := m.data[source]; copy != nil {
		return copy
	}
	copy := *source
	m.data[source] = &copy
	if source.physical {
		copy.life.references, copy.life.snapshot = 0, true
		if source.source != nil {
			record := m.records[source.source]
			if record == nil {
				value := *source.source

				value.FloatPoints = slices.Clone(source.source.FloatPoints)
				value.ShortPoints = slices.Clone(source.source.ShortPoints)
				record = &value
				m.records[source.source] = record
			}
			copy.source = record
		}
	}
	return &copy
}

func (m *currentCompactCopies) cloneBasis(source *currentCompactBasis) *currentCompactBasis {
	if source == nil {
		return nil
	}
	if copy := m.basis[source]; copy != nil {
		return copy
	}
	copy := *source
	m.basis[source] = &copy
	if source.physical {
		copy.life.references, copy.life.snapshot = 0, true
	}
	return &copy
}

func (m *currentCompactCopies) identity(source currentCompactIdentity) currentCompactIdentity {
	switch physical := source.physical.(type) {
	case nil:
	case *currentCompactData:
		source.physical = m.cloneData(physical)
	case *currentCompactBasis:
		source.physical = m.cloneBasis(physical)
	default:
		if m.issue == nil {
			m.issue = unsupportedCurrent("compact snapshot key has an unknown physical owner")
		}
		source.physical = nil
	}
	return source
}

func (m *currentCompactCopies) order(source map[currentCompactIdentity]int) map[currentCompactIdentity]int {
	if source == nil {
		return nil
	}
	out := make(map[currentCompactIdentity]int, len(source))
	for identity, order := range source {
		out[m.identity(identity)] = order
	}
	return out
}
