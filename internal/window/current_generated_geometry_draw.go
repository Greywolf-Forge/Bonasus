//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
)

func currentGeneratedGeometryDrawBorrows(row *nap.CurrentGeneratedGeometryDrawObservation) error {
	if row == nil {
		return errors.New("generated Geometry lacks its typed captured row")
	}
	if err := row.GeometryBorrow().Admit(); err != nil {
		return err
	}
	data, err := row.DataBorrow()
	if err != nil {
		return err
	}
	return data.Admit()
}

func (c currentDrawContext) appendCurrentGeneratedGeometryRow(pass *currentUnitDrawPass, row *nap.CurrentGeneratedGeometryDrawObservation, class int32) (drawErr, hideErr error) {
	if pass == nil || pass.figure == nil || pass.figure.current == nil {
		return errors.New("generated Geometry lacks its retained figure cursor"), nil
	}
	if err := c.check(); err != nil {
		return err, nil
	}
	if err := currentGeneratedGeometryDrawBorrows(row); err != nil {
		return err, nil
	}
	kind, err := row.DataKind()
	if err != nil {
		return err, nil
	}
	if kind != "NiTriShapeData" && kind != "NiTriShapeDynamicData" && kind != "NiTriStripsData" {
		return &nap.UnsupportedCurrent{Operation: "generated DRAW requires triangles or strips, got " + kind}, nil
	}
	item, shape := row.Occurrence(), row.Shape()
	if item.View.Import != -1 || item.View.Space != -1 || item.Source != "" || item.Particle || item.LegacyParticle {
		return errors.New("generated Geometry changed its originless occurrence"), nil
	}
	borrow, err := row.DataBorrow()
	if err != nil {
		return err, nil
	}
	key := currentUnitGeometry{generated: borrow, view: item.View, object: uint32(item.Object)}
	f := pass.figure
	if pass.reached == len(f.parts) {
		f.parts = append(f.parts, spatialPart{})
		f.current.geometry = append(f.current.geometry, key)
	} else if f.current.geometry[pass.reached] != key {
		c.window.releaseCurrentPart(&f.parts[pass.reached])
		f.current.geometry[pass.reached] = key
	}
	part := &f.parts[pass.reached]
	texture, drawErr := c.bindCurrentRigidProfileOperands(row, nil, &shape, "", part, class, false, false, false, nil, pass.canonicalSun)
	if drawErr == nil && pass.zeroPass(part, item.Source, uint32(item.Object)) {
		return nil, nil
	}

	if part.currentGenerated != nil {
		pass.reached++
	}
	if drawErr != nil {
		if part.node != nil {
			hide := scene{w: c.window}
			hide.set(part.node, "set_visible", false)
			hideErr = hide.err
		}
		if hideErr == nil {
			part.visible = false
		}
		return drawErr, hideErr
	}
	if part.currentGenerated == nil {
		return errors.New("generated Geometry draw did not reach its physical storage"), nil
	}
	if err := pass.completePart(part, shape.Alpha); err != nil {
		return err, nil
	}
	pass.report.Shapes++
	pass.report.Triangles += int(shape.Data.TriangleCount)
	if texture.ref != nil {
		pass.report.Textures = append(pass.report.Textures, texture.info)
	}
	return nil, nil
}

func generatedStaticTriangles(kind string, raw nap.NIFTriShapeDataRaw) (nap.NIFTriShapeDataRaw, error) {
	switch kind {
	case "NiTriShapeData":
		if raw.SourceStrips != nil {
			return raw, errors.New("generated triangle list has strip data")
		}
		return raw, nil
	case "NiTriStripsData":
		if raw.SourceStrips == nil {
			return raw, errors.New("generated strip lost its topology")
		}
	default:
		return raw, &nap.UnsupportedCurrent{Operation: "generated static upload requires triangle or strip storage"}
	}

	raw.HasTriangles = raw.SourceStrips.Strips != nil
	indices, err := currentStaticUploadIndices(raw)
	if err != nil {
		return raw, err
	}
	raw.SourceStrips = nil
	raw.TriangleIndices = make([]uint16, len(indices))
	for i, index := range indices {
		raw.TriangleIndices[i] = uint16(index)
	}
	raw.TrianglePointCount = uint32(len(indices))
	return raw, nil
}

func (w *Window) prepareCurrentGeneratedGeometry(row *nap.CurrentGeneratedGeometryDrawObservation, part *spatialPart) error {
	if err := currentGeneratedGeometryDrawBorrows(row); err != nil {
		return err
	}
	borrow, err := row.DataBorrow()
	if err != nil {
		return err
	}
	raw, revision, err := row.Streams()
	if err != nil {
		return err
	}
	kind, err := row.DataKind()
	if err != nil {
		return err
	}

	if kind == "NiTriShapeDynamicData" {
		v, vc, t, tc, e := row.DrawCounts()
		if e != nil {
			return e
		}
		if v != vc || t != tc || v != raw.VertexCount || t != raw.TriangleCount {
			return &nap.UnsupportedCurrent{Operation: "generated dynamic list requires an active native subrange"}
		}
		kind = "NiTriShapeData"
	}
	raw, err = generatedStaticTriangles(kind, raw)
	if err != nil {
		return err
	}
	pool, err := w.SharedGeometryResidency()
	if err != nil {
		return err
	}
	resident, err := pool.acquireGeneratedData(borrow, false, raw.ConsistencyType)
	if err != nil {
		return err
	}
	if part.currentGenerated == nil {
		part.currentGenerated, err = resident.newSlot()
		if err != nil {
			return err
		}
		part.currentGenerated.staticGeometry = true
	} else if part.currentGenerated.owner != resident || !part.currentGenerated.staticGeometry {
		return errors.New("static generated Geometry changed its actual slot profile")
	}
	slot := part.currentGenerated
	if err := slot.check(); err != nil {
		return err
	}
	if slot.native != nil {

		count := int(raw.TriangleCount) * 3
		if len(raw.TriangleIndices) < count || count != slot.indices || int(raw.VertexCount) != slot.vertices {
			return &nap.UnsupportedCurrent{Operation: "static generated draw changed its retained native extent"}
		}
		if len(part.indices) != count {
			return errors.New("static generated slot lost its retained topology")
		}
		for i, index := range raw.TriangleIndices[:count] {
			if part.indices[i] != int32(index) {
				return &nap.UnsupportedCurrent{Operation: "static generated draw changed its retained native index payload"}
			}
		}
	}
	uv, err := fillCurrentGeneratedGeometryStreams(raw, part)
	if err != nil {
		return err
	}
	if err := slot.uploadStreams(uv, part, revision); err != nil {
		return err
	}

	if raw.VertexColors != nil {
		_, err = borrow.AcknowledgeVertexColors(revision)
	}
	return err
}

func fillCurrentGeneratedGeometryStreams(raw nap.NIFTriShapeDataRaw, part *spatialPart) ([]nap.NIFVec2, error) {
	if part == nil {
		return nil, errors.New("generated Geometry has no transport slot")
	}
	n, count := int(raw.VertexCount), int(raw.TriangleCount)*3
	if raw.SourceStrips != nil || raw.DataFlags&0xf000 != 0 || raw.Tangents != nil || raw.Bitangents != nil {
		return nil, &nap.UnsupportedCurrent{Operation: "static generated transport requires its triangle-list P/N/COLOR/UV0 declaration"}
	}
	if n == 0 || count == 0 {
		return nil, &nap.UnsupportedCurrent{Operation: "static generated zero extent requires its actual native draw-range receiver"}
	}
	if !raw.HasVertices || raw.Vertices == nil || len(raw.Vertices) < n || !raw.HasTriangles ||
		raw.TriangleIndices == nil || len(raw.TriangleIndices) < count || raw.TrianglePointCount != uint32(count) ||
		raw.HasNormals != (raw.Normals != nil) || raw.HasVertexColors != (raw.VertexColors != nil) ||
		raw.Normals != nil && len(raw.Normals) < n || raw.VertexColors != nil && len(raw.VertexColors) < n {
		return nil, errors.New("static generated Geometry has inconsistent physical pointer/count operands")
	}
	uvCount := int(raw.DataFlags & 0x3f)
	if uvCount > 1 || len(raw.UVSets) != uvCount || uvCount == 1 && (raw.UVSets[0] == nil || len(raw.UVSets[0]) < n) {
		return nil, &nap.UnsupportedCurrent{Operation: "static generated Geometry requires its actual optional UV0 buffer"}
	}
	if len(part.points) != n {
		part.points = make([][3]float32, n)
	}
	if raw.Normals == nil {
		part.normalSource = nil
	} else if len(part.normalSource) != n {
		part.normalSource = make([][3]float32, n)
	}
	if raw.VertexColors == nil {
		part.colors = nil
	} else if len(part.colors) != n {
		part.colors = make([][4]byte, n)
	}
	finite := func(value float32) bool { return !math.IsNaN(float64(value)) && !math.IsInf(float64(value), 0) }
	for i, value := range raw.Vertices[:n] {
		if !finite(value.X) || !finite(value.Y) || !finite(value.Z) {
			return nil, errors.New("static generated Geometry has a nonfinite POSITION")
		}
		part.points[i] = [3]float32{value.X, value.Z, -value.Y}
		if raw.Normals != nil {
			normal := raw.Normals[i]
			if !finite(normal.X) || !finite(normal.Y) || !finite(normal.Z) {
				return nil, errors.New("static generated Geometry has a nonfinite NORMAL")
			}
			part.normalSource[i] = [3]float32{normal.X, normal.Y, normal.Z}
		}
		if raw.VertexColors != nil {
			color := raw.VertexColors[i]
			if !finite(color.X) || !finite(color.Y) || !finite(color.Z) || !finite(color.W) {
				return nil, errors.New("static generated Geometry has a nonfinite COLOR0")
			}
			part.colors[i] = packedCityColor(color)
		}
	}
	var uv []nap.NIFVec2
	if uvCount == 1 {
		uv = raw.UVSets[0][:n]
		for _, value := range uv {
			if !finite(value.X) || !finite(value.Y) {
				return nil, errors.New("static generated Geometry has a nonfinite UV0")
			}
		}
	}
	if len(part.indices) != count {
		part.indices = make([]int32, count)
	}
	for i, index := range raw.TriangleIndices[:count] {
		if int(index) >= n {
			return nil, errors.New("static generated triangle addresses a missing physical vertex")
		}
		part.indices[i] = int32(index)
	}
	return uv, nil
}

func generatedNoNormalShader(sh *nap.RestShape, fw, fh int) (string, int, error) {
	source, err := currentGeneratedBaseSource(sh)
	if err != nil {
		return "", 0, err
	}
	v := sh.Raster.Vertex
	if v != nil && v.Light == 0 && v.Vertex == 1 && sh.Data.HasVertexColors && len(sh.Data.VertexColors) > 0 && source != nil {
		return currentUnlitShaderSource(sh, len(sh.Data.UVSets), fw, fh, true, currentUnlitGeneratedAlpha, nil)
	}
	m := sh.Material
	zero := nap.NIFVec3{}
	if source != nil || sh.Data.HasVertexColors || v == nil || v.Light != 1 || v.Vertex != 0 || m == nil || m.Alpha != 0 || m.Ambient != zero || m.Diffuse != zero || m.Emissive != zero || m.Specular != zero ||
		sh.Alpha == nil || sh.Alpha.Flags != 0x12ed || sh.Alpha.Threshold != 0 || len(sh.Texturing.ShaderTextures) != 0 || sh.Specular != nil && sh.Specular.Flags&1 != 0 {
		return "", 0, errCurrentRigidNormalColor
	}
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return "", 0, err
	}
	code, slot, err := currentRigidSurfaceShader(sh, raster, spatialMaterial, &currentRigidSurfaceReader{slot: -1})
	if err != nil {
		return "", 0, err
	}
	return mapSpatialMaterial(code, fw, fh, false, false, false), slot, nil
}
