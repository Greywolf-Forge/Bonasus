// SPDX-License-Identifier: MIT
package nap

import (
	"errors"

	"bonasusx5/internal/lsystem"
)

type CurrentHealthModel struct {
	CurrentMeterModel
	root        int
	constructed bool
}

func (m *CurrentHealthModel) Root() int {
	if m == nil {
		return -1
	}
	return m.root
}
func (m *CurrentHealthModel) Container() int {
	if m == nil {
		return -1
	}
	return m.container
}
func (m *CurrentHealthModel) Geometry() int {
	if m == nil {
		return -1
	}
	return m.geometry
}

func (s *CurrentTree) NewHealthModel(build func() (NIFTriShapeDataRaw, lsystem.DefinitionTransform, error)) (model *CurrentHealthModel, err error) {
	if s == nil || build == nil {
		return nil, errors.New("health constructor lacks its CURRENT owner/builder")
	}
	m := &CurrentHealthModel{CurrentMeterModel: CurrentMeterModel{tree: s, container: -1, geometry: -1}, root: -1}
	if err = m.constructMeter(build); err != nil {
		return m, err
	}
	m.root, err = s.NewBillboardNode("")
	if err != nil {
		return m, err
	}

	if err = s.MaskBillboardMode(m.root, 0xfffa, 2); err != nil {
		return m, err
	}
	billboard := s.nodes[m.root]
	mode := billboard.billboard.mode
	billboard.record.BillboardMode = &mode
	if err := s.Attach(m.root, m.container, false); err != nil {
		return m, err
	}
	m.constructed = true
	return m, nil
}

func (m *CurrentHealthModel) UpdateStreams(data NIFTriShapeDataRaw, local lsystem.DefinitionTransform) error {
	if m == nil {
		return errors.New("health stream update has no physical generated shape")
	}
	return m.CurrentMeterModel.UpdateStreams(data, local)
}
func (m *CurrentHealthModel) SetVisible(visible bool) error {
	if m == nil {
		return errors.New("health visibility has no physical container")
	}
	return m.CurrentMeterModel.SetVisible(visible)
}
