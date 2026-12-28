// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

type CurrentGeometryBindingAudit struct {
	Object, DataOrdinal int
}

type CurrentGeometryDataAudit struct {
	Ordinal                    int
	SourceRecord               int32
	RawRecordIndex             uint32
	Private                    bool
	ModifiedStreams            uint8
	GroupID                    uint32
	VertexCount                uint16
	KeepFlags, CompressFlags   uint8
	HasVertices, HasNormals    bool
	DataFlags, ConsistencyType uint16
	Bounds                     [4]uint32
	HasVertexColors            bool
	AdditionalGeometryData     int32
	TriangleCount              uint16
	TrianglePointCount         uint32
	HasTriangles               bool
	Vertices, Normals          [][3]uint32
	Tangents, Bitangents       [][3]uint32
	VertexColors               [][4]uint32
	UVSets                     [][][2]uint32
	TriangleIndices            []uint16
	MatchGroups                [][]uint16
	SourceStrips               *StripTopology
}

type CurrentGeometryStateAudit struct {
	Bindings []CurrentGeometryBindingAudit
	Data     []CurrentGeometryDataAudit
}

func (s *CurrentTree) AuditGeometryData() (CurrentGeometryStateAudit, error) {
	var out CurrentGeometryStateAudit
	if s == nil {
		return out, errors.New("nil CURRENT tree for GeometryData observation")
	}
	ordinals := make(map[*CurrentGeometryData]int)
	for id, node := range s.nodes {
		if node == nil || node.shape == nil {
			continue
		}
		owner := node.shape.currentData
		if owner == nil {
			out.Bindings = append(out.Bindings, CurrentGeometryBindingAudit{Object: id, DataOrdinal: -1})
			continue
		}
		ordinal, found := ordinals[owner]
		if !found {
			if owner.value == nil {
				return CurrentGeometryStateAudit{}, fmt.Errorf("CURRENT GeometryData owner at AV %d has no retained value", id)
			}
			ordinal = len(out.Data)
			ordinals[owner] = ordinal
			value := owner.Value()
			row := CurrentGeometryDataAudit{
				Ordinal: ordinal, SourceRecord: owner.sourceRecord,
				RawRecordIndex: value.RecordIndex, Private: owner.private,
				ModifiedStreams: uint8(owner.modified),
				GroupID:         value.GroupID, VertexCount: value.VertexCount,
				KeepFlags: value.KeepFlags, CompressFlags: value.CompressFlags,
				HasVertices: value.HasVertices, HasNormals: value.HasNormals,
				DataFlags: value.DataFlags, ConsistencyType: value.ConsistencyType,
				Bounds:          [4]uint32{math.Float32bits(value.Bounds.Center.X), math.Float32bits(value.Bounds.Center.Y), math.Float32bits(value.Bounds.Center.Z), math.Float32bits(value.Bounds.Radius)},
				HasVertexColors: value.HasVertexColors, AdditionalGeometryData: value.AdditionalGeometryData,
				TriangleCount: value.TriangleCount, TrianglePointCount: value.TrianglePointCount,
				HasTriangles: value.HasTriangles,
				Vertices:     geometryAuditVec3(value.Vertices), Normals: geometryAuditVec3(value.Normals),
				Tangents: geometryAuditVec3(value.Tangents), Bitangents: geometryAuditVec3(value.Bitangents),
				TriangleIndices: slices.Clone(value.TriangleIndices), MatchGroups: cloneGeometrySlices(value.MatchGroups),
			}
			if value.VertexColors != nil {
				row.VertexColors = make([][4]uint32, len(value.VertexColors))
				for k, v := range value.VertexColors {
					row.VertexColors[k] = [4]uint32{math.Float32bits(v.X), math.Float32bits(v.Y), math.Float32bits(v.Z), math.Float32bits(v.W)}
				}
			}
			if value.UVSets != nil {
				row.UVSets = make([][][2]uint32, len(value.UVSets))
				for k, set := range value.UVSets {
					if set == nil {
						continue
					}
					row.UVSets[k] = make([][2]uint32, len(set))
					for j, v := range set {
						row.UVSets[k][j] = [2]uint32{math.Float32bits(v.X), math.Float32bits(v.Y)}
					}
				}
			}
			if value.SourceStrips != nil {
				strip := *value.SourceStrips
				strip.Lengths = slices.Clone(strip.Lengths)
				strip.Strips = cloneGeometrySlices(strip.Strips)
				strip.points = nil
				row.SourceStrips = &strip
			}
			out.Data = append(out.Data, row)
		}
		out.Bindings = append(out.Bindings, CurrentGeometryBindingAudit{Object: id, DataOrdinal: ordinal})
	}
	return out, nil
}

func geometryAuditVec3(values []NIFVec3) [][3]uint32 {
	if values == nil {
		return nil
	}
	out := make([][3]uint32, len(values))
	for k, v := range values {
		out[k] = [3]uint32{math.Float32bits(v.X), math.Float32bits(v.Y), math.Float32bits(v.Z)}
	}
	return out
}
