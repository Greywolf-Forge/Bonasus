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

	if read.data == nil || len(read.bones) != len(read.data.Bones) || !read.data.HasVertexWeights {
		return projectionError(errors.New("software skin requires matched bones and authored vertex weights"))
	}
	if read.root.err != nil {
		return projectionError(read.root.err)
	}
	for _, bone := range read.bones {
		if bone.err != nil {
			return projectionError(bone.err)
		}
	}
	shape := o.shape
	shape.Bones, shape.SkinIssue = len(read.bones), ""
	shape.Coordinates = ShapeModelLocal

	shape.Positions, shape.Normals = nil, nil
	if shape.currentData != nil {
		shape.Data = shape.currentData.drawData()
	}
	err := materializeSkinCPUOperands(profile, read, &shape)

	return shape, err
}
