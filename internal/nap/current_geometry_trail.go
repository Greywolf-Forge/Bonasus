// SPDX-License-Identifier: MIT
package nap

import "errors"

func (d *CurrentGeometryData) WriteGeneratedTrailStreams(visit func(positions []NIFVec3, uv0 []NIFVec2, colors []NIFVec4) error) error {
	if err := d.live(); err != nil {
		return err
	}
	if !d.private || d.sourceRecord != -1 || d.current.kind != "NiTriShapeData" || d.value == nil {
		return unsupportedCurrent("trail stream write requires generated physical TriShape Data")
	}
	if visit == nil {
		return errors.New("trail stream write has no reached operator")
	}
	v := d.value
	count := int(v.VertexCount)
	if !v.HasVertices || v.Vertices == nil || len(v.Vertices) < count ||
		!v.HasVertexColors || v.VertexColors == nil || len(v.VertexColors) < count ||
		v.DataFlags&0x3f != 1 || len(v.UVSets) != 1 || v.UVSets[0] == nil || len(v.UVSets[0]) < count {
		return unsupportedCurrent("trail stream write lacks its physical P/Color/UV0 allocations")
	}

	if err := d.advanceColorRevision(); err != nil {
		return err
	}
	d.modified |= currentGeometryColors

	return d.writeVertices(func(positions []NIFVec3) error {
		return visit(positions, v.UVSets[0][:count], v.VertexColors[:count])
	})
}
