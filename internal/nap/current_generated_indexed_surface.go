// SPDX-License-Identifier: MIT
package nap

import "errors"

type CurrentGeneratedIndexedSurfaceDraw struct {
	Shape              RestShape
	Transform          [12]float64
	Positions, Normals []NIFVec3
	UV                 []NIFVec2
	Indices            []int32
	Data               CurrentGeometryDataDrawBorrow
}

type CurrentGeneratedIndexedSurfaceDrawObservation struct {
	state CurrentGeneratedTexturedDrawObservation
}

func (s *CurrentTree) CaptureCurrentGeneratedIndexedSurfaceDraw(root, object int, eye NIFVec3, basis NIFMatrix3Raw, projections ...CurrentCullProjection) (*CurrentGeneratedIndexedSurfaceDrawObservation, error) {
	if s == nil || !s.valid(root) || !s.valid(object) {
		return nil, errors.New("generated indexed surface capture lacks its physical CURRENT root/Geometry")
	}
	node := s.nodes[object]
	if node.effectSnapshot {
		return nil, unsupportedCurrent("generated indexed surface capture requires its physical owner")
	}
	effects := &currentEffectObservationMemo{textures: &currentSourceTextureMemo{knownMapPixels: true}}
	draw, drawErr := s.generatedIndexedSurfaceDraw(root, object, eye, basis, effects.textures, projections...)
	out := &CurrentGeneratedIndexedSurfaceDrawObservation{}
	out.state.drawErr = drawErr
	if drawErr != nil {

		return out, nil
	}
	geometry, err := borrowCurrentGeometryDraw(node)
	if err != nil {
		return nil, err
	}
	out.state.draw, out.state.geometry = draw, geometry
	out.state.environment, out.state.environmentErr = s.currentEnvironmentEffectObservation(object, effects)
	out.state.projected, out.state.projectedErr = s.currentProjectedEffectObservations(object, effects)
	out.state.lightScope, out.state.lightScopeErr = s.LightScope(object)
	out.state.lights, out.state.lightsErr = s.CurrentLightBindings(object)
	return out, nil
}

func (s *CurrentTree) generatedIndexedSurfaceDraw(root, object int, eye NIFVec3, basis NIFMatrix3Raw, textures *currentSourceTextureMemo, projections ...CurrentCullProjection) (CurrentGeneratedTexturedDraw, error) {
	var out CurrentGeneratedTexturedDraw
	node := s.nodes[object]
	if node.origin != nil || node.shape == nil || node.skin != nil || node.shader != nil ||
		node.effectLifetime == nil || node.effectLifetime.terminal || node.effectLifetime.retired || node.geometry == nil {
		return out, unsupportedCurrent("generated indexed surface requires its live generated Geometry constructor")
	}
	d := node.shape.currentData
	if d == nil || d.snapshot || d.value == nil || !d.private || d.sourceRecord != -1 || node.geometry.data != d {
		return out, unsupportedCurrent("generated indexed surface requires the Geometry's actual private Data")
	}
	var err error
	if out.Data, err = d.DrawBorrow(); err != nil {
		return out, err
	}
	if d.current.kind != "NiTriShapeData" || !d.current.loaded {
		return out, unsupportedCurrent("generated indexed surface requires its complete triangle-list constructor")
	}
	state := node.unitProperties
	if state == nil || !state.physical || !state.prepared || state.retired ||
		state.mutation != nil || state.copyPending != nil || state.shadowPending != nil {
		return out, unsupportedCurrent("generated indexed surface lacks completed physical Properties")
	}
	vertex, err := state.reached(unitVertex).propertyFlagObservation()
	if err != nil {
		return out, err
	}

	if vertex.kind != "NiVertexColorProperty" || vertex.flagsKnown != 0xffff || vertex.flags&0x19 != 1 {
		return out, unsupportedCurrent("generated indexed surface requires known MCS0/LIGHT1")
	}
	if out.Transform, err = s.generatedDrawTransform(root, object, eye, basis, projections...); err != nil {
		return out, err
	}
	frozen := cloneCurrentGeometry(d, make(map[*CurrentGeometryData]*CurrentGeometryData))
	v := frozen.Value()
	n, count := int(v.VertexCount), int(v.TriangleCount)*3
	if n == 0 || count == 0 || v.SourceStrips != nil || !v.HasTriangles ||
		v.TrianglePointCount != uint32(count) || len(v.TriangleIndices) < count ||
		!v.HasVertices || !v.HasNormals || len(v.Vertices) < n || len(v.Normals) < n ||
		v.HasVertexColors || v.VertexColors != nil ||
		v.DataFlags&0x3f != 1 || v.DataFlags&0xf000 != 0 || len(v.UVSets) != 1 || len(v.UVSets[0]) < n ||
		v.ConsistencyType&0xf000 != 0x8000 {
		return out, unsupportedCurrent("generated indexed surface lacks its actual dynamic P/N/NULL Color/UV0/triangle streams")
	}
	out.Shape = node.currentShape()
	if out.Shape.Coordinates != ShapeModelLocal {
		return out, unsupportedCurrent("generated indexed surface requires model-local streams")
	}
	out.Shape.Object = uint32(object)
	out.Shape.currentData, out.Shape.Data = frozen, v
	projected := []RestShape{out.Shape}
	var files [][]string
	if err = projectCurrentDrawProperties(s, projected, &files); err != nil {
		return out, err
	}

	memo := &currentPropertyObservationMemo{textures: textures}
	out.Shape, err = captureCurrentDefaultDrawShape(projected[0], node, memo)
	if err != nil {
		return out, err
	}
	out.Positions, out.Normals, out.UV = v.Vertices[:n], v.Normals[:n], v.UVSets[0][:n]
	out.Indices = make([]int32, count)
	for i, index := range v.TriangleIndices[:count] {
		if int(index) >= n {
			return CurrentGeneratedTexturedDraw{}, errors.New("active generated surface triangle exceeds its physical vertex count")
		}
		out.Indices[i] = int32(index)
	}
	out.Shape.Positions, out.Shape.Normals = out.Positions, out.Normals
	return out, nil
}

func (o *CurrentGeneratedIndexedSurfaceDrawObservation) Draw() (CurrentGeneratedIndexedSurfaceDraw, error) {
	if o == nil {
		return CurrentGeneratedIndexedSurfaceDraw{}, errors.New("generated indexed surface DRAW requires its reached observation")
	}
	if o.state.drawErr != nil {
		return CurrentGeneratedIndexedSurfaceDraw{}, o.state.drawErr
	}
	d := o.state.draw
	return CurrentGeneratedIndexedSurfaceDraw{
		Shape: d.Shape, Transform: d.Transform, Positions: d.Positions, Normals: d.Normals,
		UV: d.UV, Indices: d.Indices, Data: d.Data,
	}, nil
}

func (o *CurrentGeneratedIndexedSurfaceDrawObservation) GeometryBorrow() CurrentGeometryDrawBorrow {
	if o == nil {
		return CurrentGeometryDrawBorrow{}
	}
	return o.state.GeometryBorrow()
}

func (o *CurrentGeneratedIndexedSurfaceDrawObservation) DataBorrow() (CurrentGeometryDataDrawBorrow, error) {
	if o == nil {
		return CurrentGeometryDataDrawBorrow{}, errors.New("generated indexed surface Data requires its reached observation")
	}
	return o.state.DataBorrow()
}

func (o *CurrentGeneratedIndexedSurfaceDrawObservation) Environment() (*CurrentEffectObservation, error) {
	if o == nil {
		return nil, errors.New("generated indexed surface ENV requires its reached observation")
	}
	return o.state.Environment()
}

func (o *CurrentGeneratedIndexedSurfaceDrawObservation) ProjectedEffects() ([]*CurrentEffectObservation, error) {
	if o == nil {
		return nil, errors.New("generated indexed surface projected effects require their reached observation")
	}
	return o.state.ProjectedEffects()
}

func (o *CurrentGeneratedIndexedSurfaceDrawObservation) LightScope() (CurrentLightScope, error) {
	if o == nil {
		return 0, errors.New("generated indexed surface light scope requires its reached observation")
	}
	if o.state.drawErr != nil {
		return 0, o.state.drawErr
	}
	return o.state.lightScope, o.state.lightScopeErr
}

func (o *CurrentGeneratedIndexedSurfaceDrawObservation) LightBindings() ([]CurrentBoundLight, error) {
	if o == nil {
		return nil, errors.New("generated indexed surface lights require their reached observation")
	}
	if o.state.drawErr != nil {
		return nil, o.state.drawErr
	}
	return o.state.lights, o.state.lightsErr
}
