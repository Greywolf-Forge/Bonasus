// SPDX-License-Identifier: MIT
package nap

import "errors"

type CurrentGeneratedGeometryDrawObservation struct {
	currentDrawObservation
	dataKind string
}

func (s *CurrentTree) generatedTriangleGeometry(object int) (*plotCurrentAV, *CurrentGeometryData, error) {
	if s == nil || !s.valid(object) {
		return nil, nil, errors.New("generated triangle draw lacks its physical Geometry")
	}
	n := s.nodes[object]
	life := n.effectLifetime
	if n.effectSnapshot || n.origin != nil || n.drawOrigin != nil || n.shape == nil ||
		n.geometry == nil || life == nil || life.terminal || life.retired || currentAVNamespace(n) != s ||
		n.particle() || n.legacyParticle() || n.skin != nil || n.geometry.skin != nil || n.geometry.skinPendingRetain || n.shader != nil {
		return nil, nil, unsupportedCurrent("generated triangle draw requires its live originless NULL B8/BC Geometry")
	}
	d := n.geometry.data
	if d == nil || n.shape.currentData != d || d.snapshot || !d.hasValue() || !d.private || d.sourceRecord != -1 {
		return nil, nil, unsupportedCurrent("generated triangle draw lost its actual private B4 Data")
	}
	if err := d.live(); err != nil {
		return nil, nil, err
	}
	if !d.current.loaded || d.current.commonContour {
		return nil, nil, unsupportedCurrent("generated triangle draw requires its complete Data constructor")
	}
	switch d.current.kind {
	case "NiTriShapeData", "NiTriStripsData":
		if d.dynamic.constructed {
			return nil, nil, unsupportedCurrent("static triangle Data has a different constructed suffix")
		}
	case "NiTriShapeDynamicData":
		if !d.dynamic.constructed {
			return nil, nil, unsupportedCurrent("dynamic triangle Data lacks its actual constructor suffix")
		}
	default:
		return nil, nil, unsupportedCurrent("generated triangle draw requires static lists, dynamic lists or strips")
	}
	return n, d, nil
}

func (s *CurrentTree) CaptureCurrentGeneratedGeometryDraw(item CurrentDrawObject, eye NIFVec3, basis NIFMatrix3Raw) (*CurrentGeneratedGeometryDrawObservation, error) {
	if item.cull.IsZero() || item.View.Import != -1 || item.View.Space != -1 || item.Source != "" || item.Particle || item.LegacyParticle {
		return nil, unsupportedCurrent("generated triangle capture requires its exact originless Cull occurrence")
	}
	if err := item.cull.validateItem(s, item); err != nil {
		return nil, err
	}
	if err := item.cull.checkEyeBasis(&eye, &basis); err != nil {
		return nil, err
	}
	return s.captureGeneratedGeometry(item, eye, basis)
}

func (s *CurrentTree) CapturePreparedGeneratedGeometryDraw(item CurrentDrawObject, branch CurrentAVReference, eye NIFVec3, basis NIFMatrix3Raw) (*CurrentGeneratedGeometryDrawObservation, error) {
	if !item.cull.IsZero() || item.View.Import != -1 || item.View.Space != -1 || item.Source != "" || item.Particle || item.LegacyParticle {
		return nil, unsupportedCurrent("prepared generated triangle requires its originless entity occurrence")
	}
	tree, root, err := branch.Resolve()
	if err != nil {
		return nil, err
	}
	if tree != s || !s.VisibleFrom(item.View.Root, root) || !s.VisibleFrom(root, item.Object) {
		return nil, unsupportedCurrent("prepared generated triangle outside its visible owner")
	}
	return s.captureGeneratedGeometry(item, eye, basis)
}

func (s *CurrentTree) captureGeneratedGeometry(item CurrentDrawObject, eye NIFVec3, basis NIFMatrix3Raw) (*CurrentGeneratedGeometryDrawObservation, error) {
	node, data, err := s.generatedTriangleGeometry(item.Object)
	if err != nil {
		return nil, err
	}
	dataKind := data.current.kind
	shape := node.currentShape()
	if shape.Coordinates != ShapeModelLocal || shape.Bones != 0 || shape.Shader != "" {
		return nil, unsupportedCurrent("generated triangle capture changed its physical default Geometry")
	}
	projected := []RestShape{shape}
	var files [][]string
	if err := projectCurrentDrawProperties(s, projected, &files); err != nil {
		return nil, err
	}
	effects := &currentEffectObservationMemo{textures: new(currentSourceTextureMemo)}
	properties := &currentPropertyObservationMemo{textures: effects.textures}
	out := currentDrawObservation{occurrence: item}
	out.shape, err = captureCurrentDefaultDrawShape(projected[0], node, properties)
	if err != nil {
		return nil, err
	}

	out.shape.currentData = cloneCurrentGeometry(data, make(map[*CurrentGeometryData]*CurrentGeometryData, 1))
	out.shape.Data = out.shape.currentData.Value()

	n := int(out.shape.Data.VertexCount)
	if len(out.shape.Data.Vertices) >= n {
		out.shape.Data.Vertices = out.shape.Data.Vertices[:n]
	}
	if out.shape.Data.Normals != nil && len(out.shape.Data.Normals) >= n {
		out.shape.Data.Normals = out.shape.Data.Normals[:n]
	}
	if out.shape.Data.VertexColors != nil && len(out.shape.Data.VertexColors) >= n {
		out.shape.Data.VertexColors = out.shape.Data.VertexColors[:n]
	}
	out.shape.Positions, out.shape.Normals = out.shape.Data.Vertices, out.shape.Data.Normals
	out.shape.Coordinates = ShapeModelLocal
	out.transform, out.transformErr = s.generatedDrawTransform(item.View.Root, item.Object, eye, basis, item.cull)
	out.world = node.world

	if item.cull.IsZero() && out.transformErr == nil && out.world.Scale != 0 && out.transform != currentWorldTransform(node.world) {
		for i := range out.world.Rotation {
			out.world.Rotation[i] = float32(out.transform[i] / float64(out.world.Scale))
		}
		for i := range out.world.Translation {
			out.world.Translation[i] = float32(out.transform[9+i])
		}
	}
	out.data, out.dataErr = data.DrawBorrow()
	out.effectState, out.effectStateErr = s.CurrentEffectState(item.Object)
	out.environment, out.environmentErr = s.currentEnvironmentEffectObservation(item.Object, effects)
	out.projected, out.projectedErr = s.currentProjectedEffectObservations(item.Object, effects)
	out.lightScope, out.lightScopeErr = s.LightScope(item.Object)
	out.lights, out.lightsErr = s.CurrentLightBindings(item.Object)
	out.geometry, err = borrowCurrentGeometryDraw(node)
	if err != nil {
		return nil, err
	}
	row := &CurrentGeneratedGeometryDrawObservation{currentDrawObservation: out, dataKind: dataKind}
	s.captureOrdinaryShaderRoleRow(CurrentOrdinaryShaderRoleRow{Generated: row})
	return row, nil
}

func (o *CurrentGeneratedGeometryDrawObservation) Streams() (NIFTriShapeDataRaw, uint64, error) {
	if o == nil || o.shape.currentData == nil || !o.shape.currentData.snapshot {
		return NIFTriShapeDataRaw{}, 0, errors.New("generated triangle streams lack their typed observation")
	}
	data := o.shape.currentData
	return data.Value(), data.colorRevision, nil
}

func (o *CurrentGeneratedGeometryDrawObservation) DataKind() (string, error) {
	if o == nil || o.shape.currentData == nil || !o.shape.currentData.snapshot {
		return "", errors.New("generated triangle kind lacks its typed observation")
	}
	return o.dataKind, nil
}

func (o *CurrentGeneratedGeometryDrawObservation) DrawCounts() (vertices, vertexCapacity, triangles, triangleCapacity uint16, err error) {
	v, _, err := o.Streams()
	if err != nil {
		return 0, 0, 0, 0, err
	}
	if o.shape.currentData.dynamic.constructed {
		vertices, triangles, err = o.shape.currentData.DynamicCounts()
		if err != nil {
			return 0, 0, 0, 0, err
		}
		return vertices, v.VertexCount, triangles, v.TriangleCount, nil
	}
	return v.VertexCount, v.VertexCount, v.TriangleCount, v.TriangleCount, nil
}
