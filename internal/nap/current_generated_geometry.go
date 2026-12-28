// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/lsystem"
)

func newGeneratedCurrentGeometryData(raw NIFTriShapeDataRaw, issuer *EffectIssuer, assets *CurrentAssets) (*CurrentGeometryData, error) {
	kind := "NiTriShapeData"
	if raw.SourceStrips != nil {
		kind = "NiTriStripsData"
	}
	if err := validateGeneratedGeometryArrays(raw); err != nil {
		return nil, err
	}
	if raw.SourceStrips != nil {
		raw.SourceStrips = generatedFlatStripTopology(raw.SourceStrips)
	}
	d, err := newCurrentGeometryDataHeader(kind, -1, issuer, assets)
	if err != nil {
		return nil, err
	}
	initializeCurrentGeometryDataParameters(d, raw)
	v, life := d.value, d.current

	v.TriangleCount = raw.TriangleCount
	if kind == "NiTriShapeData" {
		v.TriangleIndices = raw.TriangleIndices
		v.HasTriangles = raw.TriangleIndices != nil
		v.TrianglePointCount = uint32(raw.TriangleCount) * 3
		if raw.TriangleIndices != nil {
			life.buffers |= geometryTriangles
		}
	} else {

		v.SourceStrips = raw.SourceStrips
		life.stripCount = uint16(len(raw.SourceStrips.Lengths))
		life.stripLengthsKnown = len(raw.SourceStrips.Lengths)
		v.TriangleIndices, v.HasTriangles = raw.TriangleIndices, raw.HasTriangles
		v.TrianglePointCount = raw.TrianglePointCount
		if raw.SourceStrips.Lengths != nil {
			life.buffers |= geometryStripLengths
		}
		if raw.SourceStrips.Strips != nil {
			life.buffers |= geometryStripPoints
			d.stripPoints = &CurrentStripPoints{words: raw.SourceStrips.points, initialized: len(raw.SourceStrips.points)}
		}
	}
	life.loaded = true
	return d, nil
}

func initializeCurrentGeometryDataParameters(d *CurrentGeometryData, raw NIFTriShapeDataRaw) {
	d.private = true
	v, life := d.value, d.current
	v.ConsistencyType = 0

	v.VertexCount = raw.VertexCount
	v.Vertices, v.Normals = raw.Vertices, raw.Normals
	v.Tangents, v.Bitangents = raw.Tangents, raw.Bitangents
	v.VertexColors, v.UVSets = raw.VertexColors, raw.UVSets
	v.DataFlags = raw.DataFlags
	v.HasVertices, v.HasNormals, v.HasVertexColors = raw.Vertices != nil, raw.Normals != nil, raw.VertexColors != nil
	life.normalStride, life.uvStride = int(raw.VertexCount), int(raw.VertexCount)
	life.verticesKnown, life.colorsKnown = len(raw.Vertices)*3, len(raw.VertexColors)*4
	if raw.Normals != nil {
		life.normalsKnown = life.normalStride * 3
		if raw.DataFlags&0xf000 != 0 {
			life.normalsKnown *= 3
		}
	}
	life.uvKnown = life.uvStride * len(raw.UVSets) * 2
	if raw.Vertices != nil {
		life.buffers |= geometryVertices
	}
	if raw.Normals != nil {
		life.buffers |= geometryNormals
	}
	if raw.VertexColors != nil {
		life.buffers |= geometryColors
	}
	if raw.UVSets != nil {
		life.buffers |= geometryUV
	}
	if raw.VertexCount != 0 && raw.Vertices != nil {

		vertices := make([][3]float32, int(raw.VertexCount))
		for i, p := range raw.Vertices[:int(raw.VertexCount)] {
			vertices[i] = [3]float32{p.X, p.Y, p.Z}
		}
		bound := lsystem.FitSceneVertexBound(vertices)
		v.Bounds = NIFBoundingSphere{Center: NIFVec3{bound.Center[0], bound.Center[1], bound.Center[2]}, Radius: bound.Radius}
		d.boundsUnknown = false
	}

	d.issueStreamID()
}

func validateGeneratedGeometryArrays(v NIFTriShapeDataRaw) error {
	n := int(v.VertexCount)
	for _, a := range []struct {
		name string
		have int
		set  bool
	}{
		{"vertices", len(v.Vertices), v.Vertices != nil},
		{"normals", len(v.Normals), v.Normals != nil},
		{"colors", len(v.VertexColors), v.VertexColors != nil},
	} {
		if a.set && a.have < n {
			return fmt.Errorf("generated Geometry %s array has %d elements for WORD count %d", a.name, a.have, n)
		}
	}
	if v.Normals != nil && v.DataFlags&0xf000 != 0 && (len(v.Tangents) < n || len(v.Bitangents) < n) {
		return errors.New("generated Geometry tangent frame lacks its three normal streams")
	}
	if v.UVSets != nil {
		count := int(v.DataFlags & 0x3f)
		if len(v.UVSets) != count {
			return fmt.Errorf("generated Geometry UV pointers differ from its physical six-bit count %d", count)
		}
		for _, uv := range v.UVSets {
			if len(uv) < n {
				return errors.New("generated Geometry UV array is shorter than its WORD vertex count")
			}
		}
	}
	if strips := v.SourceStrips; strips != nil {
		if len(strips.Lengths) > math.MaxUint16 || len(strips.Lengths) != len(strips.Strips) || strips.TriangleCount != v.TriangleCount {
			return errors.New("generated TriStrips Data has inconsistent typed count/arrays")
		}
		offset := 0
		for i, count := range strips.Lengths {
			if len(strips.Strips[i]) < int(count) {
				return errors.New("generated TriStrips point array is shorter than its WORD strip length")
			}
			if strips.points != nil && (offset+int(count) > len(strips.points) || count != 0 && &strips.Strips[i][0] != &strips.points[offset]) {
				return errors.New("generated TriStrips row does not borrow its physical flat input")
			}
			offset += int(count)
		}
	} else if v.TriangleIndices != nil && len(v.TriangleIndices) < int(v.TriangleCount)*3 {
		return errors.New("generated TriShape index array is shorter than its WORD triangle count")
	}
	return nil
}

func (s *CurrentTree) newCurrentGeneratedGeometry(shape RestShape) (int, error) {
	if s == nil || s.observation {
		return -1, errors.New("generated Geometry has no live CURRENT namespace")
	}
	data := shape.currentData
	if data != nil {
		if err := data.live(); err != nil {
			return -1, err
		}
		if data.current.kind != "NiTriShapeData" && data.current.kind != "NiTriStripsData" && data.current.kind != "NiTriShapeDynamicData" && data.current.kind != "NiLinesData" {
			return -1, unsupportedCurrent("generated Geometry has no typed constructor for %s", data.current.kind)
		}
		if data.current.references == math.MaxUint32 {
			return -1, unsupportedCurrent("generated Geometry B4 retain would overflow its existing Data count")
		}
	} else {
		var err error
		data, err = newGeneratedCurrentGeometryData(shape.Data, s.effects, nil)
		if err != nil {
			return -1, err
		}
	}
	id := len(s.nodes)
	shape.Object, shape.currentData, shape.Data = uint32(id), data, data.drawData()
	n := newCurrentAV(s.constructionProfile())
	typ := "NiTriShape"
	if data.current.kind == "NiTriStripsData" {
		typ = "NiTriStrips"
	} else if data.current.kind == "NiLinesData" {
		typ = "NiLines"
	}
	n.shape, n.record = &shape, &NIFRecordRange{Type: typ}
	initializeCurrentAVLifetime(n)
	n.effectLifetime.namespace = s
	n.unitProperties = &currentUnitProperties{physical: true, linked: true}
	n.extras = currentExtraList{physical: true}
	if err := initializeCurrentGeometryLifetime(n); err != nil {
		return -1, err
	}
	n.geometry.issuer, n.geometry.assets = s.effects, data.current.assets
	if n.geometry.issuer == nil {
		n.geometry.issuer = data.current.issuer
	}
	n.nameOwner = currentNameOwner{manager: n.geometry.issuer.currentNames()}
	if err := setCurrentGeometryData(n, data, true); err != nil {
		return -1, err
	}
	s.nodes = append(s.nodes, n)
	if s.root < 0 {
		s.root = id
	}
	return id, nil
}
