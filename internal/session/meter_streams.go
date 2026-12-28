// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func meterGeometryStreams(vertices []presentation.BarVertex, indices []int32, constructor bool, translation [3]float32) (nap.NIFTriShapeDataRaw, lsystem.DefinitionTransform, error) {
	var data nap.NIFTriShapeDataRaw
	local := lsystem.DefinitionTransform{Rotation: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1}
	if len(vertices) > math.MaxUint16 || len(indices)%3 != 0 || len(indices)/3 > math.MaxUint16 {
		return data, local, errors.New("meter topology exceeds NiTriShapeData")
	}
	data.NIFGeometryDataRaw = nap.NIFGeometryDataRaw{
		VertexCount: uint16(len(vertices)), HasVertices: true, DataFlags: 1,
		HasVertexColors: true, AdditionalGeometryData: -1,
		Vertices: make([]nap.NIFVec3, len(vertices)), VertexColors: make([]nap.NIFVec4, len(vertices)),
		UVSets: [][]nap.NIFVec2{make([]nap.NIFVec2, len(vertices))},
	}
	points := make([][3]float32, len(vertices))
	for index, v := range vertices {
		points[index] = v.XYZ
		data.Vertices[index] = nap.NIFVec3{X: v.XYZ[0], Y: v.XYZ[1], Z: v.XYZ[2]}
		data.VertexColors[index] = nap.NIFVec4{X: v.RGBA[0], Y: v.RGBA[1], Z: v.RGBA[2], W: v.RGBA[3]}
		data.UVSets[0][index] = nap.NIFVec2{X: v.UV[0], Y: v.UV[1]}
	}
	data.TriangleCount = uint16(len(indices) / 3)
	data.TrianglePointCount = uint32(len(indices))
	data.HasTriangles = true
	data.TriangleIndices = make([]uint16, len(indices))
	for i, index := range indices {
		if index < 0 || int(index) >= len(vertices) {
			return data, local, errors.New("invalid meter topology")
		}
		data.TriangleIndices[i] = uint16(index)
	}

	if constructor {
		bound := lsystem.FitSceneVertexBound(points)
		data.Bounds = nap.NIFBoundingSphere{Center: nap.NIFVec3{X: bound.Center[0], Y: bound.Center[1], Z: bound.Center[2]}, Radius: bound.Radius}
	}
	local.Translation = translation
	return data, local, nil
}
