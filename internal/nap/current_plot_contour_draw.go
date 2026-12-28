// SPDX-License-Identifier: MIT
package nap

type currentContourDrawKind uint8

const (
	currentContourDrawNone currentContourDrawKind = iota
	currentContourDrawCommon
	currentContourDrawPlot
	currentContourDrawProjectedCommon
)

func (o *CurrentRigidDrawObservation) IsPlotContour() bool {
	return o != nil && o.plotContour
}

func (o *CurrentSkinCPUDrawObservation) IsPlotContour() bool {
	return o != nil && o.plotContour != nil
}

func (s *PlotMetadata) CaptureCurrentPlotContourDraw(item CurrentDrawObject, eye NIFVec3, basis NIFMatrix3Raw) (*CurrentRigidDrawObservation, error) {
	if !s.validMetadataTree() || s.sourceOwner != s || s.source != nil ||
		s.publication != nil || s.phase != plotActorDone || s.deform.active {
		return nil, unsupportedCurrent("Plot contour capture requires its completed physical metadata")
	}
	if s.sourceLineage != nil && (s.sourceLineage.busy || s.sourceLineage.failed != nil) {
		return nil, unsupportedCurrent("Plot contour capture overlaps an unfinished SOURCE publication operation")
	}
	family, err := s.ClassifyCurrentRigidDraw(item)
	if err != nil {
		return nil, err
	}
	if family != CurrentRigidDrawGenerated {
		return nil, unsupportedCurrent("Plot contour capture requires its registered generated Geometry")
	}
	index := -1
	for at := range s.contours {
		if s.contours[at].Object == item.Object {
			index = at
			break
		}
	}
	if index < 0 || !s.contours[index].physicalDeformComplete {
		return nil, unsupportedCurrent("Plot contour capture lacks its completed physical initial deformation")
	}
	node, data, err := s.physicalContourRow(index)
	if err != nil {
		return nil, err
	}
	if data.ModifiedStreams() {
		return nil, unsupportedCurrent("Plot contour capture does not admit modified streams")
	}
	out, err := s.captureCurrentDefaultDrawFields(item, eye, basis, nil, currentContourDrawPlot, node, node.currentDrawImport())
	if err != nil {
		return nil, err
	}
	return &CurrentRigidDrawObservation{currentDrawObservation: out, plotContour: true}, nil
}

func (b CurrentGeometryDataDrawBorrow) plotContourAllocation() (*CurrentGeometryAllocation, error) {
	if err := b.Admit(); err != nil {
		return nil, err
	}
	d := b.data
	if d.current.commonContour || !d.private || d.source != nil || d.sourceRecord != -1 ||
		d.allocation == nil || !d.current.loaded || d.value == nil ||
		(d.current.kind != "NiTriShapeData" && d.current.kind != "NiTriStripsData") {
		return nil, unsupportedCurrent("Plot contour allocation lacks its captured private Data constructor")
	}
	if d.ModifiedStreams() {
		return nil, unsupportedCurrent("Plot contour draw does not admit modified streams")
	}
	return d.allocation, nil
}

func (o *CurrentRigidDrawObservation) PlotContourAllocation() (*CurrentGeometryAllocation, error) {
	if !o.IsPlotContour() || o.IsCommonContour() {
		return nil, unsupportedCurrent("Plot contour allocation requires its completed immutable capture")
	}
	if err := o.GeometryBorrow().Admit(); err != nil {
		return nil, err
	}
	borrow, err := o.DataBorrow()
	if err != nil {
		return nil, err
	}
	allocation, err := borrow.plotContourAllocation()
	if err != nil {
		return nil, err
	}
	frozen := o.shape.currentData
	if frozen == nil || !frozen.snapshot || frozen.rendererSource != borrow.data ||
		frozen.allocation != allocation || !frozen.private || frozen.ModifiedStreams() {
		return nil, unsupportedCurrent("Plot contour capture lost its unchanged physical Data observation")
	}
	return allocation, nil
}

func (o *CurrentRigidDrawObservation) ContourType1Allocation() (*CurrentGeometryAllocation, error) {
	if o.IsProjectedCommonContour() {
		return o.ProjectedCommonContourAllocation()
	}
	if o.IsCommonContour() == o.IsPlotContour() {
		return nil, unsupportedCurrent("Type1 contour allocation requires exactly one qualified capture family")
	}
	if o.IsCommonContour() {
		return o.CommonContourAllocation()
	}
	return o.PlotContourAllocation()
}

func (b CurrentGeometryDataDrawBorrow) AttachedContourType1Allocation() (*CurrentGeometryAllocation, error) {
	if err := b.Admit(); err != nil {
		return nil, err
	}
	d := b.data
	d.lockRendererData()
	attached := d.current.rendererContourType1 && d.resident != nil
	d.unlockRendererData()
	if !attached || !d.private || d.source != nil || d.sourceRecord != -1 ||
		d.allocation == nil || !d.current.loaded || d.value == nil ||
		(d.current.kind != "NiTriShapeData" && d.current.kind != "NiTriStripsData") {
		return nil, unsupportedCurrent("contour Type1 allocation has no actual attached descriptor classification")
	}
	if d.ModifiedStreams() {
		return nil, unsupportedCurrent("contour Type1 draw does not admit modified streams")
	}
	return d.allocation, nil
}
