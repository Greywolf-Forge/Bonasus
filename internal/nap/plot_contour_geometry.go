// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"slices"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
)

type PlotContourGeometry struct {
	remainingDepth *NIFZBufferPropertyRaw
	Shape          RestShape
	RelativeZ      []float32
	Bound          lsystem.SceneBound
	UseZ           bool
}

func (shape *RestShape) contourData() NIFTriShapeDataRaw {
	if shape.currentData != nil {
		return shape.currentData.Value()
	}
	return shape.Data
}

func CopyPlotContourGeometry(shape RestShape, useZ bool) (*PlotContourGeometry, error) {
	d := shape.contourData()
	shape.Data = d
	count := len(d.Vertices)
	if count == 0 || count != int(d.VertexCount) || !d.HasVertices || d.HasVertexColors && len(d.VertexColors) != count {
		return nil, errors.New("invalid registered Plot contour geometry")
	}
	if strip := d.SourceStrips; strip != nil {
		if len(strip.Lengths) == 0 || len(strip.Lengths) != len(strip.Strips) {
			return nil, errors.New("invalid Plot contour strip storage")
		}
		indices := 0
		copyTopology := &StripTopology{TriangleCount: strip.TriangleCount, Lengths: slices.Clone(strip.Lengths), Strips: make([][]uint16, len(strip.Strips))}
		for i, run := range strip.Strips {
			if len(run) != int(strip.Lengths[i]) {
				return nil, errors.New("invalid Plot contour strip length")
			}
			indices += len(run)
		}
		if indices != int(strip.TriangleCount)+2*len(strip.Strips) || indices > 65535 {
			return nil, errors.New("invalid Plot contour strip copy extent")
		}
		copyTopology.points = make([]uint16, indices)
		offset := 0
		for _, run := range strip.Strips {
			offset += copy(copyTopology.points[offset:], run)
		}
		copyTopology.Strips = stripRowViews(copyTopology.Lengths, copyTopology.points)
		shape.Data.SourceStrips = copyTopology

		shape.Data.TriangleCount = copyTopology.TriangleCount
	}
	shape.Data.Vertices = slices.Clone(d.Vertices)
	shape.Data.Normals = slices.Clone(d.Normals)
	shape.Data.Tangents = slices.Clone(d.Tangents)
	shape.Data.Bitangents = slices.Clone(d.Bitangents)
	shape.Data.VertexColors = slices.Clone(d.VertexColors)
	shape.Data.TriangleIndices = slices.Clone(d.TriangleIndices)
	shape.Data.UVSets = make([][]NIFVec2, len(d.UVSets))
	for i, values := range d.UVSets {
		shape.Data.UVSets[i] = slices.Clone(values)
	}
	shape.Positions = slices.Clone(shape.Positions)
	shape.Normals = slices.Clone(shape.Normals)
	shape.Name, shape.Shader, shape.Hidden = "", "", false
	shape.Data.MatchGroups = nil
	shape.Data.GroupID = 0
	shape.Data.KeepFlags = 0
	shape.Data.CompressFlags = 0
	shape.Data.DataFlags &= 0xf03f
	shape.Data.ConsistencyType = 0
	shape.Data.AdditionalGeometryData = -1
	geometry := &PlotContourGeometry{Shape: shape, RelativeZ: make([]float32, count), UseZ: useZ}
	if shape.localDepthProperties > 1 {
		geometry.remainingDepth = shape.Raster.Depth
	}
	var issuer *EffectIssuer
	var assets *CurrentAssets
	if source := shape.currentData; source != nil && source.current != nil {
		issuer, assets = source.current.issuer, source.current.assets
	}

	owner, err := newGeneratedCurrentGeometryData(geometry.Shape.Data, issuer, assets)
	if err != nil {
		return nil, err
	}
	geometry.Shape.Data = owner.Value()
	owner.value = &geometry.Shape.Data
	geometry.Shape.currentData = owner
	b := geometry.Shape.Data.Bounds
	geometry.Bound = lsystem.SceneBound{Center: [3]float32{b.Center.X, b.Center.Y, b.Center.Z}, Radius: b.Radius}
	return geometry, nil
}

func (geometry *PlotContourGeometry) InstallContourDepth() {
	if geometry.UseZ {
		return
	}
	if geometry.remainingDepth != nil {
		geometry.Shape.Raster.Depth = geometry.remainingDepth
	} else {
		geometry.Shape.Raster.Depth = &NIFZBufferPropertyRaw{Flags: 13, TestFunction: 3}
	}
}

func (geometry *PlotContourGeometry) RegisterWorld(world lsystem.DefinitionTransform, reference float32) {
	_ = geometry.registerWorldReference(world, func() (float32, error) { return reference, nil })
}

func (geometry *PlotContourGeometry) registerWorldReference(world lsystem.DefinitionTransform, reference func() (float32, error)) error {

	matrix := pc24.ScaledRotation(world.Rotation, world.Scale)
	worldZ := make([]float32, len(geometry.Shape.Data.Vertices))
	for i, v := range geometry.Shape.Data.Vertices {
		position := pc24.TransformPoint(matrix, [3]float32{v.X, v.Y, v.Z}, &world.Translation)
		worldZ[i] = position[2]
	}
	z, err := reference()
	if err != nil {
		return err
	}
	for i, value := range worldZ {
		geometry.RelativeZ[i] = float32(pc24.Sub(float64(value), float64(z)))
	}
	return nil
}
