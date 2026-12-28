// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
	"slices"
)

type CurrentCompletedContourProjection struct {
	rows    map[int]currentProjectedContourInput
	failure error
}

type currentProjectedContourInput struct {
	geometry    CurrentGeometryDrawBorrow
	data        CurrentGeometryDataDrawBorrow
	frozen      *CurrentGeometryData
	stripPoints []uint16
	failure     error
}

func (m *CurrentModelMetadata) ProjectContourGeometryForDraw(c CurrentModelContourProjectionCall) (*CurrentCompletedContourProjection, error) {
	done, err := m.ProjectContourGeometry(c)
	if err != nil || !done {
		return nil, err
	}

	out := &CurrentCompletedContourProjection{}
	if c.Tree == nil || c.Tree != m.state.CurrentTree || m.state.contours == nil {
		out.failure = unsupportedCurrent("completed common projection lost its physical metadata")
		return out, nil
	}
	out.rows = make(map[int]currentProjectedContourInput, len(m.state.contours))
	for _, row := range m.state.contours {
		input, err := completedProjectedContourInput(c.Tree, row)
		if _, exists := out.rows[row.Object]; exists {
			err = unsupportedCurrent("completed common projection repeats one physical Geometry")
		}
		input.failure = err
		out.rows[row.Object] = input
	}
	return out, nil
}

func completedProjectedContourInput(tree *CurrentTree, row PlotContourRegistration) (currentProjectedContourInput, error) {
	if !tree.valid(row.Object) || row.PlotContourGeometry == nil || row.contourRecord == nil {
		return currentProjectedContourInput{}, unsupportedCurrent("completed common projection lost its registered contour")
	}
	node := tree.nodes[row.Object]
	if node.shape != &row.PlotContourGeometry.Shape || node.geometry == nil {
		return currentProjectedContourInput{}, unsupportedCurrent("completed common projection changed its physical Geometry")
	}
	geometry, err := borrowCurrentGeometryDraw(node)
	if err != nil {
		return currentProjectedContourInput{}, err
	}
	data := node.geometry.data
	if data == nil {
		return currentProjectedContourInput{}, unsupportedCurrent("completed common projection has no reached Data")
	}
	borrow, err := data.DrawBorrow()
	if err != nil {
		return currentProjectedContourInput{}, err
	}
	if _, err := borrow.projectedCommonContourAllocation(); err != nil {
		return currentProjectedContourInput{}, err
	}
	if data.consistency() != 0x4001 {
		return currentProjectedContourInput{}, unsupportedCurrent("completed common projection lacks its physical4001 tail")
	}
	frozen := cloneCurrentGeometry(data, make(map[*CurrentGeometryData]*CurrentGeometryData, 1))
	input := currentProjectedContourInput{geometry: geometry, data: borrow, frozen: frozen}
	if data.value.SourceStrips != nil {

		input.stripPoints = slices.Clone(data.value.SourceStrips.points)
	}
	return input, nil
}

func (s *CurrentTree) CaptureCurrentProjectedCommonContourDraw(completed *CurrentCompletedContourProjection, item CurrentDrawObject, eye NIFVec3, basis NIFMatrix3Raw) (*CurrentRigidDrawObservation, error) {
	if completed == nil {
		return nil, unsupportedCurrent("projected common draw lacks completed physical projection")
	}
	if completed.failure != nil {
		return nil, completed.failure
	}
	input, ok := completed.rows[item.Object]
	if !ok {
		return nil, unsupportedCurrent("projected common draw has no completed row")
	}
	if input.failure != nil {
		return nil, input.failure
	}
	family, err := s.ClassifyCurrentRigidDraw(item)
	if err != nil {
		return nil, err
	}
	if family != CurrentRigidDrawCommonContour {
		return nil, unsupportedCurrent("projected common draw requires physical common registration")
	}
	node := s.nodes[item.Object]
	life := node.effectLifetime
	if node.effectSnapshot || node.replaced || life == nil || life.terminal || life.retired ||
		node.geometry == nil || node.geometry.drawGate != input.geometry.gate || node.geometry.data != input.data.data {
		return nil, unsupportedCurrent("projected common draw changed its completed Geometry/Data")
	}
	if _, err := input.admit(); err != nil {
		return nil, err
	}
	out, err := s.captureCurrentDefaultDrawFields(item, eye, basis, nil, currentContourDrawProjectedCommon, node, node.currentDrawImport())
	if err != nil {
		return nil, err
	}
	row := &CurrentRigidDrawObservation{currentDrawObservation: out, projectedContour: &input}
	if _, err := row.ProjectedCommonContourAllocation(); err != nil {
		return nil, err
	}
	s.captureOrdinaryShaderRoleRow(CurrentOrdinaryShaderRoleRow{Rigid: row})
	return row, nil
}

func (o *CurrentRigidDrawObservation) IsProjectedCommonContour() bool {
	return o != nil && o.projectedContour != nil && !o.commonContour && !o.plotContour
}

func (b CurrentGeometryDataDrawBorrow) projectedCommonContourAllocation() (*CurrentGeometryAllocation, error) {
	if err := b.Admit(); err != nil {
		return nil, err
	}
	d := b.data
	if !d.current.commonContour || !d.private || d.source != nil || d.sourceRecord != -1 ||
		d.allocation == nil || !d.current.loaded || d.value == nil ||
		(d.current.kind != "NiTriShapeData" && d.current.kind != "NiTriStripsData") {
		return nil, unsupportedCurrent("projected common allocation lost its physical Data constructor")
	}
	return d.allocation, nil
}

func (p currentProjectedContourInput) admit() (*CurrentGeometryAllocation, error) {
	if p.failure != nil {
		return nil, p.failure
	}
	if err := p.geometry.Admit(); err != nil {
		return nil, err
	}
	allocation, err := p.data.projectedCommonContourAllocation()
	if err != nil {
		return nil, err
	}
	d, frozen := p.data.data, p.frozen
	if frozen == nil || !frozen.snapshot || frozen.rendererSource != d || !frozen.private ||
		frozen.allocation != allocation || frozen.streamID != d.streamID ||
		frozen.streamIDKnown != d.streamIDKnown || frozen.stripPoints != d.stripPoints ||
		frozen.modified != d.modified || frozen.boundsUnknown != d.boundsUnknown ||
		!sameProjectedContourPayload(frozen.Value(), d.Value()) {
		return nil, unsupportedCurrent("projected common capture is stale against physical payload")
	}
	var points []uint16
	if d.value.SourceStrips != nil {
		points = d.value.SourceStrips.points
	}
	if !sameProjectedSlice(p.stripPoints, points, func(a, b uint16) bool { return a == b }) {
		return nil, unsupportedCurrent("projected common capture changed physical strip points")
	}
	return allocation, nil
}

func (o *CurrentRigidDrawObservation) ProjectedCommonContourAllocation() (*CurrentGeometryAllocation, error) {
	if !o.IsProjectedCommonContour() || o.geometry != o.projectedContour.geometry {
		return nil, unsupportedCurrent("projected common allocation requires its sealed capture")
	}
	if o.dataErr != nil {
		return nil, o.dataErr
	}
	if !o.data.SameOwner(o.projectedContour.data) {
		return nil, unsupportedCurrent("projected common capture changed its Data borrow")
	}
	allocation, err := o.projectedContour.admit()
	if err != nil {
		return nil, err
	}
	frozen := o.shape.currentData
	proof := o.projectedContour.frozen
	if frozen == nil || !frozen.snapshot || frozen.rendererSource != o.data.data ||
		!frozen.private || frozen.allocation != allocation || frozen.modified != proof.modified ||
		frozen.streamID != proof.streamID || frozen.streamIDKnown != proof.streamIDKnown ||
		frozen.stripPoints != proof.stripPoints || frozen.boundsUnknown != proof.boundsUnknown ||
		!sameProjectedContourPayload(frozen.Value(), proof.Value()) {
		return nil, unsupportedCurrent("projected common row changed its completed frozen payload")
	}
	return allocation, nil
}

type CurrentProjectedContourType1Identity struct {
	data       CurrentGeometryDataDrawBorrow
	allocation *CurrentGeometryAllocation
}

func (v CurrentProjectedContourType1Identity) IsZero() bool { return v.allocation == nil }
func (v CurrentProjectedContourType1Identity) SameOwner(b CurrentGeometryDataDrawBorrow) bool {
	return !v.IsZero() && v.data.SameOwner(b)
}
func (v CurrentProjectedContourType1Identity) Allocation() (*CurrentGeometryAllocation, error) {
	if v.IsZero() {
		return nil, unsupportedCurrent("projected Type1 identity has no completed constructor")
	}
	allocation, err := v.data.projectedCommonContourAllocation()
	if err != nil {
		return nil, err
	}
	d := v.data.data
	d.lockRendererData()
	attached := d.current.rendererContourType1 && d.resident != nil
	d.unlockRendererData()
	if allocation != v.allocation || !attached {
		return nil, unsupportedCurrent("projected Type1 identity lost its physical attachment")
	}
	held, err := v.data.RendererData()
	if err != nil {
		return nil, err
	}
	if held == nil {
		return nil, unsupportedCurrent("projected Type1 identity has no physical Data descriptor")
	}
	return allocation, nil
}

func (o *CurrentRigidDrawObservation) ProjectedContourType1Identity() (CurrentProjectedContourType1Identity, error) {
	allocation, err := o.ProjectedCommonContourAllocation()
	if err != nil {
		return CurrentProjectedContourType1Identity{}, err
	}
	return CurrentProjectedContourType1Identity{data: o.data, allocation: allocation}, nil
}

func (o *CurrentRigidDrawObservation) prepareProjectedCommonContour(renderer ContourType1Renderer) (ContourType1Resident, error) {
	if _, err := o.ProjectedCommonContourAllocation(); err != nil {
		return nil, err
	}
	if renderer == nil {
		return nil, errors.New("projected common draw lacks its actual Type1 renderer")
	}
	borrow, frozen := o.data, o.shape.currentData.Value()
	word := borrow.data.consistency()

	if word != 0x4001 && word != 0x4000 {
		return nil, unsupportedCurrent("projected common draw lost its completed consistency family")
	}
	old, err := borrow.RendererData()
	if err != nil {
		return nil, err
	}
	var resident ContourType1Resident
	if old == nil {
		if word != 0x4001 || frozen.ConsistencyType != 0x4001 {
			return nil, unsupportedCurrent("projected common cold draw requires its actual4001 postimage")
		}
		resident, err = constructCurrentType1(borrow, frozen, renderer, o.attachProjectedContourType1RendererData)
		if err != nil {
			return resident, err
		}
	} else {
		var ok bool
		resident, ok = old.(ContourType1Resident)
		if !ok {
			return nil, unsupportedCurrent("projected common draw reached another Data descriptor")
		}
	}
	return completeCurrentType1(borrow, frozen, resident, func() error {
		_, err := o.ProjectedCommonContourAllocation()
		return err
	})
}

func (o *CurrentRigidDrawObservation) attachProjectedContourType1RendererData(resident GeometryResident) error {
	if _, err := o.ProjectedCommonContourAllocation(); err != nil {
		return err
	}
	b := o.data
	d := b.data
	d.lockRendererData()
	defer d.unlockRendererData()
	if err := b.Admit(); err != nil {
		return err
	}
	if err := b.attachType1RendererDataLocked(resident); err != nil {
		return err
	}
	d.current.rendererContourType1 = true
	return nil
}

func sameProjectedContourPayload(a, b NIFTriShapeDataRaw) bool {
	word := func(w uint16) bool { return w == 0x4001 || w == 0x4000 }
	if !word(a.ConsistencyType) || !word(b.ConsistencyType) ||
		a.RecordIndex != b.RecordIndex || a.GroupID != b.GroupID || a.VertexCount != b.VertexCount ||
		a.KeepFlags != b.KeepFlags || a.CompressFlags != b.CompressFlags || a.HasVertices != b.HasVertices ||
		a.DataFlags != b.DataFlags || a.HasNormals != b.HasNormals ||
		a.HasVertexColors != b.HasVertexColors || a.AdditionalGeometryData != b.AdditionalGeometryData ||
		a.TriangleCount != b.TriangleCount || a.TrianglePointCount != b.TrianglePointCount ||
		a.HasTriangles != b.HasTriangles || !sameProjectedVec3(a.Bounds.Center, b.Bounds.Center) ||
		math.Float32bits(a.Bounds.Radius) != math.Float32bits(b.Bounds.Radius) ||
		!sameProjectedSlice(a.Vertices, b.Vertices, sameProjectedVec3) ||
		!sameProjectedSlice(a.Normals, b.Normals, sameProjectedVec3) ||
		!sameProjectedSlice(a.Tangents, b.Tangents, sameProjectedVec3) ||
		!sameProjectedSlice(a.Bitangents, b.Bitangents, sameProjectedVec3) ||
		!sameProjectedSlice(a.VertexColors, b.VertexColors, sameProjectedVec4) ||
		!sameProjectedSlice(a.UVSets, b.UVSets, func(a, b []NIFVec2) bool {
			return sameProjectedSlice(a, b, func(a, b NIFVec2) bool {
				return math.Float32bits(a.X) == math.Float32bits(b.X) && math.Float32bits(a.Y) == math.Float32bits(b.Y)
			})
		}) {
		return false
	}
	words := func(a, b uint16) bool { return a == b }
	rows := func(a, b []uint16) bool { return sameProjectedSlice(a, b, words) }
	if !sameProjectedSlice(a.TriangleIndices, b.TriangleIndices, words) ||
		!sameProjectedSlice(a.MatchGroups, b.MatchGroups, rows) || (a.SourceStrips == nil) != (b.SourceStrips == nil) {
		return false
	}
	return a.SourceStrips == nil || a.SourceStrips.TriangleCount == b.SourceStrips.TriangleCount &&
		sameProjectedSlice(a.SourceStrips.Lengths, b.SourceStrips.Lengths, words) &&
		sameProjectedSlice(a.SourceStrips.Strips, b.SourceStrips.Strips, rows)
}

func sameProjectedSlice[T any](a, b []T, equal func(T, T) bool) bool {
	return (a == nil) == (b == nil) && slices.EqualFunc(a, b, equal)
}
func sameProjectedVec3(a, b NIFVec3) bool {
	return math.Float32bits(a.X) == math.Float32bits(b.X) &&
		math.Float32bits(a.Y) == math.Float32bits(b.Y) && math.Float32bits(a.Z) == math.Float32bits(b.Z)
}
func sameProjectedVec4(a, b NIFVec4) bool {
	return sameProjectedVec3(NIFVec3{a.X, a.Y, a.Z}, NIFVec3{b.X, b.Y, b.Z}) &&
		math.Float32bits(a.W) == math.Float32bits(b.W)
}
