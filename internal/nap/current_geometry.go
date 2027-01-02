// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"slices"
)

type CurrentGeometryAllocation struct{ constructed byte }

type CurrentGeometryData struct {
	allocation      *CurrentGeometryAllocation
	streamID        uint16
	releasedInputs  uint16
	streamIDKnown   bool
	stripPoints     *CurrentStripPoints
	source          *Rig
	sourceRecord    int32
	value           *NIFTriShapeDataRaw
	projection      *NIFTriShapeDataRaw
	resident        GeometryResident
	private         bool
	colorRevision   uint64
	modified        currentGeometryStreams
	morphApplied    bool
	legacyParticles *currentLegacyParticleData
	dynamic         currentDynamicGeometry
	lines           currentLinesGeometry
	current         *currentGeometryDataLifetime
	rendererSource  *CurrentGeometryData
	snapshot        bool
	flatTopology    bool
	boundsUnknown   bool
}

func (d *CurrentGeometryData) FlatTopology() bool { return d.flatTopology }

func (d *CurrentGeometryData) SourceRecord() int32 { return d.sourceRecord }

func (d *CurrentGeometryData) NormalsOnly() bool {
	if d == nil || d.projection == nil || d.value == nil {
		return false
	}
	only := func(v *NIFTriShapeDataRaw) bool {
		return v.DataFlags&0xf000 == 0 && v.HasNormals && v.VertexCount != 0 &&
			len(v.Normals) == int(v.VertexCount) && v.Tangents == nil && v.Bitangents == nil
	}
	value := d.Value()
	return d.projection.VertexCount == value.VertexCount && only(d.projection) && only(&value)
}

func (d *CurrentGeometryData) Value() NIFTriShapeDataRaw {
	d.lockRendererData()
	value := *d.value
	d.unlockRendererData()
	return value
}

func (d *CurrentGeometryData) lockRendererData() {
	if d.current != nil {
		d.current.rendererMu.Lock()
	}
}
func (d *CurrentGeometryData) unlockRendererData() {
	if d.current != nil {
		d.current.rendererMu.Unlock()
	}
}
func (d *CurrentGeometryData) hasValue() bool {
	if d == nil {
		return false
	}
	d.lockRendererData()
	present := d.value != nil
	d.unlockRendererData()
	return present
}

func (d *CurrentGeometryData) StaticSourceAllocation() (*CurrentGeometryAllocation, error) {
	if d == nil || d.allocation == nil || d.source == nil || d.private || d.ModifiedStreams() {
		return nil, unsupportedCurrent("raw partition resource requires its immutable physical SOURCE Data allocation")
	}
	return d.allocation, nil
}

func (d *CurrentGeometryData) SourceAllocation() (*CurrentGeometryAllocation, error) {
	if d == nil || d.allocation == nil || d.source == nil || d.private {
		return nil, unsupportedCurrent("rigid draw requires its physical SOURCE Data allocation")
	}
	return d.allocation, nil
}

func (d *CurrentGeometryData) Bound() (NIFBoundingSphere, error) {
	if d == nil || d.value == nil {
		return NIFBoundingSphere{}, errors.New("CURRENT GeometryData has no bound receiver")
	}
	if d.boundsUnknown {
		return NIFBoundingSphere{}, unsupportedCurrent("CURRENT GeometryData bound was not written by its constructor or Load")
	}
	return d.value.Bounds, nil
}

func (d *CurrentGeometryData) Resident() GeometryResident {
	d.lockRendererData()
	resident := d.resident
	d.unlockRendererData()
	return resident
}

func (d *CurrentGeometryData) setRendererData(resident GeometryResident) {
	d.lockRendererData()
	d.resident = resident
	d.unlockRendererData()
}

func (d *CurrentGeometryData) drawData() NIFTriShapeDataRaw {
	value := d.Value()
	if d.projection == nil {
		return value
	}
	v := *d.projection
	if d.modified&currentGeometryVertices != 0 {
		v.Vertices = value.Vertices
	}
	if d.modified&currentGeometryNormals != 0 {
		v.Normals = value.Normals
	}
	if d.modified&currentGeometryTangents != 0 {
		v.Tangents = value.Tangents
	}
	if d.modified&currentGeometryBitangents != 0 {
		v.Bitangents = value.Bitangents
	}
	if d.modified&currentGeometryColors != 0 {
		v.VertexColors, v.HasVertexColors = value.VertexColors, value.HasVertexColors
	}
	if d.modified&currentGeometryUV != 0 {
		v.UVSets = value.UVSets
	}
	v.ConsistencyType = value.ConsistencyType
	v.Bounds = value.Bounds
	return v
}

func (s *RestShape) CurrentGeometryData() *CurrentGeometryData { return s.currentData }

func (s *CurrentTree) GeometryData(object int) (*CurrentGeometryData, error) {
	if s != nil && s.valid(object) && s.nodes[object].legacyParticle() {
		n := s.nodes[object]
		if n.effectSnapshot && n.geometryObserved != nil {
			return n.geometryObserved, nil
		}
		if n.geometry != nil && n.geometry.data != nil {
			return n.geometry.data, nil
		}
		return nil, unsupportedCurrent("CURRENT old Particles has no observed Data receiver")
	}
	if s == nil || !s.valid(object) || s.nodes[object].shape == nil || s.nodes[object].shape.currentData == nil {
		return nil, errors.New("CURRENT geometry has no retained Data owner")
	}
	return s.nodes[object].shape.currentData, nil
}

func retainCurrentGeometry(rig *Rig, record *NIFRecordRange, shape RestShape, byRecord map[int32]*CurrentGeometryData) (RestShape, error) {
	ref := recordLink(*record, "geometry-data")
	if ref < -1 {
		return RestShape{}, errors.New("CURRENT geometry has an invalid Data reference")
	}
	if ref == -1 {

		value := shape.Data
		shape.currentData = &CurrentGeometryData{sourceRecord: -1, value: &value, private: true}
	} else {
		if rig == nil || int(ref) >= len(rig.geometry.Walk.Records) || shape.Data.RecordIndex != uint32(ref) {
			return RestShape{}, errors.New("CURRENT geometry Data does not match its physical source record")
		}
		typ := rig.geometry.Walk.Records[ref].Type
		if typ != "NiTriShapeData" && typ != "NiTriStripsData" {
			return RestShape{}, fmt.Errorf("CURRENT geometry Data #%d has type %s", ref, typ)
		}
		owner := byRecord[ref]
		if owner == nil {
			value := shape.Data
			projection := shape.Data
			owner = &CurrentGeometryData{allocation: &CurrentGeometryAllocation{}, source: rig, sourceRecord: ref, value: &value, projection: &projection}
			byRecord[ref] = owner
		}
		shape.currentData = owner
	}
	shape.Data = shape.currentData.drawData()
	return shape, nil
}

func (n *plotCurrentAV) currentShape() RestShape {
	shape := *n.shape
	shape.currentShader = n.shader
	shape.currentShaderState = nil
	if origin := n.currentDrawImport(); origin != nil && origin.tree != nil {
		shape.currentShaderState = origin.tree.shaders[n.shader]
	}
	if shape.currentData != nil {
		shape.Data = shape.currentData.drawData()
	}
	return shape
}

func cloneCurrentGeometry(d *CurrentGeometryData, copied map[*CurrentGeometryData]*CurrentGeometryData) *CurrentGeometryData {
	if d == nil {
		return nil
	}
	if found := copied[d]; found != nil {
		return found
	}

	d.lockRendererData()
	copy := *d
	value := *d.value
	d.unlockRendererData()
	if !copy.snapshot && copy.current != nil {
		copy.rendererSource = d
	}
	copy.current, copy.snapshot = nil, true
	if copy.private {
		value.Vertices = slices.Clone(value.Vertices)
		value.Normals = slices.Clone(value.Normals)
		value.Tangents = slices.Clone(value.Tangents)
		value.Bitangents = slices.Clone(value.Bitangents)
		value.VertexColors = slices.Clone(value.VertexColors)
		value.TriangleIndices = slices.Clone(value.TriangleIndices)
		value.UVSets = cloneGeometrySlices(value.UVSets)
		value.MatchGroups = cloneGeometrySlices(value.MatchGroups)
		if value.SourceStrips != nil {
			strip := *value.SourceStrips
			strip.Lengths = slices.Clone(strip.Lengths)
			strip.Strips = cloneGeometrySlices(strip.Strips)
			strip.points = nil
			value.SourceStrips = &strip
		}
	} else {
		if copy.modified&currentGeometryVertices != 0 {
			value.Vertices = slices.Clone(value.Vertices)
		}
		if copy.modified&currentGeometryNormals != 0 {
			value.Normals = slices.Clone(value.Normals)
		}
		if copy.modified&currentGeometryTangents != 0 {
			value.Tangents = slices.Clone(value.Tangents)
		}
		if copy.modified&currentGeometryBitangents != 0 {
			value.Bitangents = slices.Clone(value.Bitangents)
		}
		if copy.modified&currentGeometryColors != 0 {
			value.VertexColors = slices.Clone(value.VertexColors)
		}
		if copy.modified&currentGeometryUV != 0 {
			value.UVSets = cloneGeometrySlices(value.UVSets)
		}
	}
	copy.legacyParticles = d.legacyParticles.snapshot()
	if d.lines.constructed {
		copy.lines.connections = slices.Clone(d.lines.connections)
	}
	copy.value = &value
	copied[d] = &copy
	return &copy
}

func cloneGeometrySlices[T any](source [][]T) [][]T {
	if source == nil {
		return nil
	}
	result := make([][]T, len(source))
	for i, values := range source {
		result[i] = slices.Clone(values)
	}
	return result
}
