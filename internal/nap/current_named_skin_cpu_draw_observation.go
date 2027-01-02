// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

func (o *CurrentNamedSkinDrawObservation) SoftwareShape(profile *SkinCPUProjection) (RestShape, error) {

	if profile == nil || !profile.ready {
		return RestShape{}, errors.New("software Skin view requires its initialized renderer profile")
	}
	if o == nil {
		return RestShape{}, errors.New("software Skin shape requires its reached named observation")
	}
	if o.softwareErr != nil {
		return RestShape{}, o.softwareErr
	}
	read := &o.palette
	projectionError := func(err error) (RestShape, error) {
		return RestShape{}, fmt.Errorf("CURRENT Geometry %d Skin projection: %w", o.occurrence.Object, err)
	}

	if !completeSkinCPUData(read) {
		return projectionError(errors.New("software skin requires matched bones and authored vertex weights"))
	}
	if read.root.err != nil {
		return projectionError(read.root.err)
	}
	for _, bone := range read.bones[:len(read.data.Bones)] {
		if bone.err != nil {
			return projectionError(bone.err)
		}
	}
	shape := o.shape
	shape.Bones, shape.SkinIssue = len(read.data.Bones), ""
	shape.Coordinates = ShapeModelLocal

	shape.Positions, shape.Normals = nil, nil
	if shape.currentData != nil {
		shape.Data = shape.currentData.drawData()
	}
	var err error
	var binormal, tangent bool
	if selection, ok := shape.CurrentShaderSelection(); ok && selection.Declaration != nil {
		for _, element := range selection.Declaration.elements {
			binormal = binormal || element.Semantic == 14
			tangent = tangent || element.Semantic == 13
		}
	}
	if (binormal || tangent) && !shape.currentData.NormalsOnly() {
		if !binormal || !tangent || shape.currentData == nil {
			return shape, unsupportedCurrent("software Skin requires both basis destinations and physical Data")
		}
		data := shape.currentData.Value()
		n := int(data.VertexCount)
		shape.Positions, shape.Normals = make([]NIFVec3, n), make([]NIFVec3, n)
		shape.Data.Tangents, shape.Data.Bitangents = make([]NIFVec3, n), make([]NIFVec3, n)
		err = profile.deformBasis(read, data, shape.Positions, shape.Normals, shape.Data.Tangents, shape.Data.Bitangents)
	} else {
		err = materializeSkinCPUOperands(profile, read, &shape)
	}

	return shape, err
}
