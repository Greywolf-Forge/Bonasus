//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "unit_mesh.h"
#include "scene.h"
*/
import "C"

import (
	"errors"
	"math"
	"unsafe"

	"bonasusx5/internal/nap"
)

func (l *Land) bindCurrentFlagSoftwareGeometry(pose *nap.Pose, shape *nap.RestShape, part *spatialPart, class int32, plotSize float32, shift vec3) error {
	return l.bindCurrentFlagSoftwareGeometryOperands(currentRigidTreeOperands{pose: pose, object: int(shape.Object)}, shape, part, class, plotSize, shift)
}

func (l *Land) bindCurrentFlagSoftwareGeometryOperands(inputs currentRigidDrawOperands, shape *nap.RestShape, part *spatialPart, class int32, plotSize float32, shift vec3) error {
	return l.currentDrawContext(plotSize, shift).bindNamedSoftwareGeometry(inputs, shape, part, class, 0, l.units.port, plotUnitLayer)
}

func (l *Land) bindCurrentFlagRigidProgram(input *packetFlagInputs, shape *nap.RestShape, part *spatialPart, program *currentUnitProgram, class int32, shift vec3, plotSize float32) error {
	c := l.currentDrawContext(plotSize, shift)
	if err := c.bindPacketFlagGeometry(input, c.parent, shape, part, program, class); err != nil {
		return err
	}
	return l.window.publishCurrentFlagMaterialOperands(input, nil, shape, part, program, nil, nil)
}

func (part *spatialPart) softwareUV(shape *nap.RestShape, slot int) ([]nap.NIFVec2, error) {
	set := 0
	if part.currentProgram == nil || part.currentProgram.mechFixed == nil && part.currentProgram.fx == nil {
		if shape.Texturing == nil || slot < 0 || len(shape.Texturing.Textures) <= slot || !shape.Texturing.Textures[slot].Enabled {
			return nil, &nap.UnsupportedCurrent{Operation: "software draw lacks its BASE map"}
		}
		set = int(shape.Texturing.Textures[slot].UVSet)
	} else if len(shape.Data.UVSets) == 0 {
		return make([]nap.NIFVec2, len(shape.Positions)), nil
	}
	if set >= len(shape.Data.UVSets) || len(shape.Data.UVSets[set]) != len(shape.Positions) {
		return nil, &nap.UnsupportedCurrent{Operation: "software draw lacks its BASE UV stream"}
	}
	return shape.Data.UVSets[set], nil
}

func (c currentDrawContext) bindNamedSoftwareGeometry(inputs interface{ DrawTransform() ([12]float64, error) }, shape *nap.RestShape, part *spatialPart, class int32, slot int, root nodeRef, layer int) error {
	w := c.window
	if w == nil || root == nil {
		return errors.New("named software Skin requires a Window and its actual parent")
	}
	if shape.Coordinates != nap.ShapeModelLocal {
		return errors.New("Flag software receiver requires explicitly model-local streams")
	}
	if data := shape.CurrentGeometryData(); data == nil || data.Resident() != nil && !data.ModifiedStreams() {
		return &nap.UnsupportedCurrent{Operation: "Flag CPU scratch cannot replace a native resident SOURCE allocation"}
	}
	if len(shape.Positions) != int(shape.Data.VertexCount) || len(shape.Normals) != 0 && len(shape.Normals) != len(shape.Positions) {
		return errors.New("Flag software draw lacks complete reached POSITION/NORMAL")
	}
	uv, err := part.softwareUV(shape, slot)
	if err != nil {
		return err
	}
	world, err := inputs.DrawTransform()
	if err != nil {
		return err
	}
	indices, same, valid := softwareIndices(part.indices, shape.Data.TriangleIndices, len(shape.Positions))
	if !valid {
		return errors.New("Flag triangle addresses a missing CURRENT vertex")
	}
	program := part.currentProgram
	if err := program.check(); err != nil {
		return err
	}
	if part.mesh != nil && (len(part.points) != len(shape.Positions) || !same) {
		w.releaseCurrentPart(part)
		part.currentProgram = program
	}
	if len(part.points) != len(shape.Positions) {
		part.points = make([][3]float32, len(shape.Positions))
	}
	if len(shape.Normals) == 0 {
		part.normalSource = nil
	} else if len(part.normalSource) != len(shape.Positions) {
		part.normalSource = make([][3]float32, len(shape.Positions))
	}
	for index, point := range shape.Positions {
		part.points[index] = [3]float32{point.X, point.Z, -point.Y}
		for _, value := range part.points[index] {
			if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
				return errors.New("nonfinite CURRENT Flag position")
			}
		}
		if part.normalSource == nil {
			continue
		}
		normal := shape.Normals[index]
		if program.flag != nil || program.fx != nil {

			part.normalSource[index] = [3]float32{normal.X, normal.Y, normal.Z}
			continue
		}
		input := [3]float64{float64(normal.X), float64(normal.Y), float64(normal.Z)}
		for row := range 3 {
			value := world[row*3]*input[0] + world[row*3+1]*input[1] + world[row*3+2]*input[2]
			if math.IsNaN(value) || math.IsInf(value, 0) || math.Abs(value) > math.MaxFloat32 {
				return errors.New("nonfinite CURRENT Flag world normal")
			}
			part.normalSource[index][row] = float32(value)
		}
	}
	if program.fx != nil {
		if err := program.fx.softwareAttributes(shape, part); err != nil {
			return err
		}
	}
	part.indices, part.renderLayer, part.bodyClass = indices, layer, int(class)
	if part.mesh == nil {
		w.untrackedLightWrite("Flag software publication is outside the tracked CURRENT light bind")
		if err := w.createSpatialPartUnderTarget(root, c.target, shape, part, program.texture, program.code, slot); err != nil {
			return err
		}
	} else {
		upload := w.borrowSceneCall("", 0)
		defer w.releaseSceneCall(upload)
		w.untrackedLightWrite("Flag software publication is outside the tracked CURRENT light bind")
		if C.x5_unit_mesh_deformed_update(part.mesh,
			(*C.float)(unsafe.Pointer(unsafe.SliceData(part.points))),
			(*C.float)(unsafe.Pointer(unsafe.SliceData(uv))),
			nil, (*C.float)(unsafe.Pointer(unsafe.SliceData(part.normalSource))),
			(*C.float)(unsafe.Pointer(unsafe.SliceData(part.tangentSource))),
			(*C.float)(unsafe.Pointer(unsafe.SliceData(part.binormalSource))),
			(*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(part.colors))), C.size_t(len(part.points)), &upload.failure) == 0 {
			return errors.New(C.GoString(&upload.failure.text[0]))
		}
	}
	if !program.same(part) {
		return errors.New("Flag software draw lost its actual retained Shader identity")
	}

	s := scene{w: w}
	if !part.visible || slot != 0 || c.target.owner != nil {
		s.set(part.node, "set_visible", false)
		part.visible = false
		if s.err != nil {
			return s.err
		}
	}
	if err := c.publishTransform(part, world); err != nil {
		return err
	}
	if c.sourceClip != nil {
		c.sourceClip.publish(&s, part)
	}
	return s.err
}
