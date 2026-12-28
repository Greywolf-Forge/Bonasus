// SPDX-License-Identifier: MIT
package nap

import "errors"

type CurrentGeneratedColorDrawObservation struct {
	draw     CurrentGeneratedColorDraw
	drawErr  error
	geometry CurrentGeometryDrawBorrow
	data     CurrentGeometryDataDrawBorrow
	dataErr  error
}

func (s *CurrentTree) CaptureCurrentGeneratedColorDraw(root, object int, eye NIFVec3, basis NIFMatrix3Raw, projections ...CurrentCullProjection) (*CurrentGeneratedColorDrawObservation, error) {
	if s == nil || !s.valid(root) || !s.valid(object) {
		return nil, errors.New("generated draw capture lacks its physical CURRENT root/Geometry")
	}
	node := s.nodes[object]
	if node.effectSnapshot {
		return nil, unsupportedCurrent("generated draw capture requires its physical owner, not a CURRENT snapshot")
	}
	draw, drawErr := s.GeneratedColorDraw(root, object, eye, basis, projections...)
	out := &CurrentGeneratedColorDrawObservation{drawErr: drawErr}
	if drawErr != nil {

		return out, nil
	}
	geometry, err := borrowCurrentGeometryDraw(node)
	if err != nil {
		return nil, err
	}
	out.geometry = geometry
	out.data, out.dataErr = draw.Shape.currentData.DrawBorrow()
	out.draw = freezeCurrentGeneratedColorDraw(draw)
	return out, nil
}

func freezeCurrentGeneratedColorDraw(draw CurrentGeneratedColorDraw) CurrentGeneratedColorDraw {
	shape := draw.Shape
	shape.currentData = nil
	shape.currentShader, shape.currentShaderState = nil, nil
	shape.unitMaterial = currentUnitPropertyRef{}
	shape.currentFog = currentFogPropertyBinding{}
	shape.Data = NIFTriShapeDataRaw{}
	shape.Normals, shape.TextureFiles, shape.Texturing = nil, nil, nil
	shape.Positions = draw.Positions
	if shape.Material != nil {
		value := *shape.Material
		value.current = nil
		shape.Material = &value
	}
	if shape.Alpha != nil {
		value := *shape.Alpha
		value.current = nil
		shape.Alpha = &value
	}
	if shape.Specular != nil {
		value := *shape.Specular
		shape.Specular = &value
	}
	if shape.Raster.Vertex != nil {
		value := *shape.Raster.Vertex
		shape.Raster.Vertex = &value
	}
	if shape.Raster.Depth != nil {
		value := *shape.Raster.Depth
		shape.Raster.Depth = &value
	}
	if shape.Raster.Stencil != nil {
		value := *shape.Raster.Stencil
		shape.Raster.Stencil = &value
	}
	draw.Shape = shape
	return draw
}

func (o *CurrentGeneratedColorDrawObservation) Draw() (CurrentGeneratedColorDraw, error) {
	if o == nil {
		return CurrentGeneratedColorDraw{}, errors.New("generated draw requires its reached observation")
	}
	return o.draw, o.drawErr
}

func (o *CurrentGeneratedColorDrawObservation) GeometryBorrow() CurrentGeometryDrawBorrow {
	if o == nil {
		return CurrentGeometryDrawBorrow{}
	}
	return o.geometry
}

func (o *CurrentGeneratedColorDrawObservation) DataBorrow() (CurrentGeometryDataDrawBorrow, error) {
	if o == nil {
		return CurrentGeometryDataDrawBorrow{}, errors.New("generated Data borrow requires its reached observation")
	}
	if o.drawErr != nil {
		return CurrentGeometryDataDrawBorrow{}, o.drawErr
	}
	return o.data, o.dataErr
}
