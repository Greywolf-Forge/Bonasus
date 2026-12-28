// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/lsystem"
	"errors"
)

func (m *CurrentModelMetadata) AppendCutRecord(record *lsystem.Circle) error {
	if record == nil {
		return nil
	}
	if m == nil {
		return errors.New("direct cut append lacks its common model owner")
	}
	if m.state.cuts == nil {
		m.state.cuts = new(PlotCutRegistration)
	}
	m.state.cuts.circles = append(m.state.cuts.circles, record)
	return nil
}
