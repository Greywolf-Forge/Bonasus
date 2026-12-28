// SPDX-License-Identifier: MIT
package nap

import "errors"

type currentDynamicGeometry struct {
	constructed     bool
	activeVertices  uint16
	activeTriangles uint16
}

func (s *CurrentTree) NewDynamicTriShapeData(raw NIFTriShapeDataRaw, activeVertices, activeTriangles uint16) (*CurrentGeometryData, error) {
	if s == nil || s.observation || s.effects == nil {
		return nil, unsupportedCurrent("dynamic GeometryData requires its construction process")
	}
	if raw.SourceStrips != nil {
		return nil, unsupportedCurrent("dynamic TriShape Data cannot adopt TriStrips storage")
	}

	base := raw
	base.VertexCount, base.TriangleCount = activeVertices, activeTriangles
	d, err := newGeneratedCurrentGeometryData(base, s.effects, nil)
	if err != nil {
		return nil, err
	}

	d.value.TriangleCount = raw.TriangleCount
	d.dynamic.activeTriangles = activeTriangles
	d.dynamic.activeVertices = activeVertices
	d.current.kind = "NiTriShapeDynamicData"
	d.dynamic.constructed = true
	d.value.VertexCount = raw.VertexCount
	d.value.TrianglePointCount = uint32(raw.TriangleCount) * 3
	return d, nil
}

func (d *CurrentGeometryData) liveDynamicGeometry() error {
	if err := d.live(); err != nil {
		return err
	}
	if !d.dynamic.constructed || d.current.kind != "NiTriShapeDynamicData" || d.value == nil {
		return unsupportedCurrent("dynamic GeometryData requires its actual typed constructor")
	}
	return nil
}

func (d *CurrentGeometryData) SetDynamicActiveVertices(count uint16) error {
	if err := d.liveDynamicGeometry(); err != nil {
		return err
	}
	d.dynamic.activeVertices = count
	return nil
}

func (d *CurrentGeometryData) SetDynamicActiveTriangles(count uint16) error {
	if err := d.liveDynamicGeometry(); err != nil {
		return err
	}
	d.dynamic.activeTriangles = count
	return nil
}

func (d *CurrentGeometryData) DynamicCounts() (vertices, triangles uint16, err error) {
	if d == nil || !d.dynamic.constructed || d.value == nil {
		return 0, 0, unsupportedCurrent("dynamic counts lack a typed Data observation")
	}
	if !d.snapshot {
		if err := d.liveDynamicGeometry(); err != nil {
			return 0, 0, err
		}
	}
	return d.dynamic.activeVertices, d.dynamic.activeTriangles, nil
}

func (d *CurrentGeometryData) WriteDynamicGeometryStreams(visit func([]NIFVec3, []NIFVec2, []NIFVec4, []uint16) error) error {
	if err := d.liveDynamicGeometry(); err != nil {
		return err
	}
	if visit == nil {
		return errors.New("dynamic GeometryData write has no reached operator")
	}
	v := d.value
	if !d.private || d.sourceRecord != -1 || v.Vertices == nil || v.VertexColors == nil ||
		v.DataFlags&0x3f != 1 || len(v.UVSets) != 1 || v.UVSets[0] == nil || v.TriangleIndices == nil {
		return unsupportedCurrent("dynamic geometry write lacks its actual generated P/UV0/RGBA/U16 arrays")
	}

	if err := d.advanceColorRevision(); err != nil {
		return err
	}
	d.modified |= currentGeometryVertices | currentGeometryColors | currentGeometryUV
	return visit(v.Vertices, v.UVSets[0], v.VertexColors, v.TriangleIndices)
}

func (s *CurrentTree) NewGeometryFromData(data *CurrentGeometryData) (int, error) {
	if s == nil || s.observation {
		return -1, unsupportedCurrent("generated Geometry construction requires a physical CURRENT namespace")
	}
	if data == nil {
		return -1, errors.New("generated Geometry requires a non-NULL Data parameter")
	}

	return s.newCurrentGeneratedGeometry(RestShape{Coordinates: ShapeModelLocal, currentData: data})
}

func (r CurrentAVReference) SetGeometryData(data *CurrentGeometryData) error {
	if err := r.live(); err != nil {
		return err
	}
	n := r.node
	if n.effectLifetime == nil || n.effectLifetime.terminal || n.geometry == nil || n.particle() || n.geometry.particleData != nil {
		return unsupportedCurrent("Geometry Data exchange lacks its live physical B4 receiver")
	}
	if data == nil {
		return nil
	}
	if err := prepareCurrentGeometryDataCollision(n); err != nil {
		return err
	}

	return setCurrentGeometryData(n, data, false)
}

func prepareCurrentGeometryDataCollision(node *plotCurrentAV) error {
	collision := node.collision
	if collision == nil {
		if !node.effectLifetime.collisionKnownNull {
			return unsupportedCurrent("Geometry Data exchange requires actual A8.v44/v40 before B4 equality")
		}
		return nil
	}

	if err := collision.physical(); err != nil {
		return err
	}

	return node.collision.updateWorld()
}

func (d *CurrentGeometryData) StoreBound(value NIFBoundingSphere) error {
	if err := d.live(); err != nil {
		return err
	}
	if d.value == nil {
		return errors.New("GeometryData bound store lacks its physical header")
	}
	d.setBound(value)
	return nil
}
