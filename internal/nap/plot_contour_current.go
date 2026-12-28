// SPDX-License-Identifier: MIT
package nap

import (
	"errors"

	"bonasusx5/internal/lsystem"
)

type currentPlotContourDeform struct {
	active, started, completed bool
	index                      int
	geometry                   *PlotContourGeometry
}

func (s *PlotMetadata) deformCurrentContour(index int, deform func(*PlotContourGeometry, lsystem.DefinitionTransform) error) (err error) {
	row := s.contours[index]
	s.contours[index].physicalDeformComplete = false
	s.deform = currentPlotContourDeform{active: true, index: index, geometry: row.PlotContourGeometry}
	defer func() { s.deform = currentPlotContourDeform{} }()
	if err = deform(row.PlotContourGeometry, s.nodes[row.Object].world); err != nil {
		return err
	}

	if index >= len(s.contours) || s.contours[index].Object != row.Object ||
		s.contours[index].PlotContourGeometry != row.PlotContourGeometry {
		return unsupportedCurrent("Plot deformation changed its reached registration")
	}
	if err = s.updateAndParents(row.Object); err != nil {
		return err
	}
	s.contours[index].physicalDeformComplete = s.deform.completed
	return nil
}

func (s *PlotMetadata) physicalContourRow(index int) (*plotCurrentAV, *CurrentGeometryData, error) {
	if !s.validMetadataTree() || s.sourceOwner != s || s.source != nil || s.publication != nil ||
		index < 0 || index >= len(s.contours) {
		return nil, nil, unsupportedCurrent("Plot contour requires its exact physical metadata registration")
	}
	row := &s.contours[index]
	g := row.PlotContourGeometry
	if g == nil || !s.valid(row.Object) {
		return nil, nil, unsupportedCurrent("Plot contour registration has no current Geometry")
	}
	node := s.nodes[row.Object]
	life := node.effectLifetime
	if life == nil || life.terminal || life.retired || node.effectSnapshot || node.replaced ||
		currentAVNamespace(node) != s.CurrentTree || node.origin != nil || node.drawOrigin == nil ||
		node.drawOrigin.tree != s.CurrentTree || node.geometry == nil || node.shape != &g.Shape {
		return nil, nil, unsupportedCurrent("Plot contour lost its live registered Geometry constructor")
	}
	data := g.Shape.currentData
	if data == nil || node.geometry.data != data || data.value != &g.Shape.Data {
		return nil, nil, unsupportedCurrent("Plot contour registration changed its physical B4/header")
	}
	if err := data.live(); err != nil {
		return nil, nil, err
	}
	if data.snapshot || !data.private || data.source != nil || data.sourceRecord != -1 ||
		data.allocation == nil || !data.current.loaded || data.current.commonContour ||
		(data.current.kind != "NiTriShapeData" && data.current.kind != "NiTriStripsData") {
		return nil, nil, unsupportedCurrent("Plot contour lacks its private physical Data constructor")
	}
	return node, data, nil
}

func (s *PlotMetadata) WriteCurrentContourVertices(g *PlotContourGeometry, visit func([]NIFVec3) error) error {
	if s == nil || s.phase != plotGeometryPrepared || !s.deform.active ||
		s.deform.geometry != g || s.deform.started {
		return unsupportedCurrent("Plot contour storage requires its active initial Deform callback")
	}
	_, data, err := s.physicalContourRow(s.deform.index)
	if err != nil {
		return err
	}
	if s.contours[s.deform.index].PlotContourGeometry != g {
		return unsupportedCurrent("Plot contour storage received another registered geometry")
	}
	if visit == nil {
		return errors.New("Plot contour storage has no reached vertex receiver")
	}
	if data.ModifiedStreams() || data.Resident() != nil {
		return unsupportedCurrent("Plot contour initialization requires unchanged unresident private storage")
	}
	count := int(data.value.VertexCount)
	vertices := data.value.Vertices
	if vertices == nil || len(vertices) < count {
		return unsupportedCurrent("Plot contour storage lacks its physical vertex count")
	}
	s.deform.started = true
	data.maskConsistency(0x0fff, 0)
	if err := visit(vertices[:count]); err != nil {
		return err
	}
	_, actual, err := s.physicalContourRow(s.deform.index)
	if err != nil {
		return err
	}
	if actual != data || len(data.value.Vertices) != len(vertices) ||
		len(vertices) != 0 && &data.value.Vertices[0] != &vertices[0] ||
		data.ModifiedStreams() || data.Resident() != nil {
		return unsupportedCurrent("Plot contour vertex receiver changed its initial physical storage")
	}
	data.orConsistency(1)
	data.maskConsistency(0x0fff, 0x4000)
	s.deform.completed = true
	return nil
}
