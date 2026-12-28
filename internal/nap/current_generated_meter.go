// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/lsystem"
	"errors"
)

type CurrentMeterModel struct {
	tree                     *CurrentTree
	container, geometry      int
	meterConstructed, hidden bool
	closePhase               currentHealthClosePhase
	closeOutput              *plotCurrentAV
	closeFailure             error
}

func (m *CurrentMeterModel) Container() int {
	if m == nil {
		return -1
	}
	return m.container
}
func (m *CurrentMeterModel) Geometry() int {
	if m == nil {
		return -1
	}
	return m.geometry
}

func (s *CurrentTree) NewMeterModel(build func() (NIFTriShapeDataRaw, lsystem.DefinitionTransform, error)) (*CurrentMeterModel, error) {
	if s == nil || build == nil {
		return nil, errors.New("meter constructor lacks its CURRENT owner/builder")
	}
	m := &CurrentMeterModel{tree: s, container: -1, geometry: -1}
	return m, m.constructMeter(build)
}

func (m *CurrentMeterModel) constructMeter(build func() (NIFTriShapeDataRaw, lsystem.DefinitionTransform, error)) (err error) {
	s := m.tree
	locals := new(CurrentGeneratedPropertyCleanupError)
	defer func() {
		if err != nil && len(locals.slots) != 0 {
			locals.cause = err
			err = locals
		}
	}()
	m.container = s.NewNode("")
	data, local, err := build()
	if err != nil {
		return err
	}
	m.geometry, err = s.NewGeometry(RestShape{Coordinates: ShapeModelLocal, Data: data})
	if err != nil {
		return err
	}

	property := func(kind string) (CurrentPropertyReference, error) {
		ref, err := s.effects.NewCurrentProperty(kind)
		if err != nil {
			return ref, err
		}
		slot := new(currentPropertyPointerSlot)
		locals.slots = append(locals.slots, slot)
		return ref, slot.set(ref.ref)
	}
	shade, err := property("NiShadeProperty")
	if err != nil {
		return err
	}
	if err = shade.MaskFlags(0xfffe, 0); err != nil {
		return err
	}
	vertex, err := property("NiVertexColorProperty")
	if err != nil {
		return err
	}
	if err = vertex.MaskFlags(0xffcf, 8); err != nil {
		return err
	}
	if err = vertex.MaskFlags(0xfff8, 0); err != nil {
		return err
	}
	alpha, err := property("NiAlphaProperty")
	if err != nil {
		return err
	}

	for _, mask := range [][2]uint16{{0xffff, 1}, {0xffed, 0x0c}, {0xfeff, 0xe0}, {0xffff, 0x0200}, {0xf7ff, 0x1400}} {
		if err = alpha.MaskFlags(mask[0], mask[1]); err != nil {
			return err
		}
	}
	for _, ref := range []CurrentPropertyReference{alpha, vertex, shade} {
		if err = s.AttachPropertyReference(m.geometry, ref); err != nil {
			return err
		}
	}
	if err = s.Attach(m.container, m.geometry, false); err != nil {
		return err
	}
	if err = s.SetLocal(m.geometry, local); err != nil {
		return err
	}
	if err = s.PrepareUnitProperties(m.container); err != nil {
		return err
	}

	if err = locals.FinishCleanup(); err != nil {
		return err
	}

	m.hidden = true
	if err := s.Hide(m.container, true); err != nil {
		return err
	}
	m.meterConstructed = true
	return nil
}

func (m *CurrentMeterModel) UpdateStreams(data NIFTriShapeDataRaw, local lsystem.DefinitionTransform) error {
	if m == nil || m.tree == nil || m.closePhase != currentHealthLive || !m.tree.valid(m.geometry) {
		return errors.New("meter stream update has no physical generated shape")
	}
	d, err := m.tree.GeometryData(m.geometry)
	if err != nil {
		return err
	}
	old := d.value
	if !d.private || d.sourceRecord != -1 || len(old.Vertices) != len(data.Vertices) ||
		len(old.VertexColors) != len(data.VertexColors) || len(old.UVSets) != 1 || len(data.UVSets) != 1 ||
		len(old.UVSets[0]) != len(data.UVSets[0]) || len(old.Vertices) < 4 {
		return errors.New("meter update changed its physical stream layout")
	}

	copy(old.VertexColors, data.VertexColors)
	copy(old.Vertices[4:], data.Vertices[4:])
	copy(old.UVSets[0][4:], data.UVSets[0][4:])
	if err := m.tree.SetLocal(m.geometry, local); err != nil {
		return err
	}
	if d.Resident() != nil {
		return unsupportedCurrent("reached generated health renderer dirty5 requires its dynamic upload receiver")
	}
	return nil
}

func (m *CurrentMeterModel) SetVisible(visible bool) error {
	if m == nil || m.tree == nil || m.closePhase != currentHealthLive || m.container < 0 {
		return errors.New("meter visibility has no physical container")
	}
	m.hidden = !visible
	return m.tree.Hide(m.container, !visible)
}
